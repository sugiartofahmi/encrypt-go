package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"go-service/infrastructure/config"
	"go-service/infrastructure/databases"
	"go-service/infrastructure/integrations"
	"go-service/infrastructure/middlewares"
	"go-service/infrastructure/singleton"

	customerInterfaces "go-service/domain/customer/interfaces"
	customerRepositories "go-service/domain/customer/repositories"
	customerServices "go-service/domain/customer/services"

	healthController "go-service/presentation/api/health/controller"
	customerController "go-service/presentation/api/v1/customer/controller"

	redisFactory "go-service/infrastructure/redis/factories"
	redisInterfaces "go-service/infrastructure/redis/interfaces"
	redisServices "go-service/infrastructure/redis/services"

	"go-service/infrastructure/crypto"

	"github.com/opensearch-project/opensearch-go/v4/opensearchapi"

	"go-service/migration"
	"go-service/seeder"
)

var (
	router                  *gin.Engine
	redisCache              redisInterfaces.RedisCacheInterface
	cryptoProvider          *crypto.Provider
	cryptoBidx              *crypto.BlindIndexer
	customerQueryRepository customerInterfaces.CustomerQueryRepositoryInterface
	customerStoreRepository customerInterfaces.CustomerStoreRepositoryInterface
	customerService         customerInterfaces.CustomerServiceInterface
	execMigration           *string
	flagMigration           *string
	migrationFileName       *string
	autoMigrateFlag         *string
	flagSeeder              *string
	seederTarget            *string
)

func main() {
	extractArgs()
	initializeSingleton()
	runnerMigration()
	runnerAutoMigrate()
	runnerSeeder()
	initializeRouter()
	initializeRepositories()
	initializeServices()
	initializeControllers()
	initializeHttpServer()
}

func extractArgs() {
	execMigration = flag.String("exec", "up", "--exec [up/down/fresh/create]")
	flagMigration = flag.String("migration", "false", "--migration [true/false]")
	migrationFileName = flag.String("fileName", "", "--fileName <name>")
	autoMigrateFlag = flag.String("automigrate", "false", "--automigrate [true/false]")
	flagSeeder = flag.String("seed", "false", "--seed [true/false]")
	seederTarget = flag.String("target", "", "--target [SeederName,...] (optional)")
	flag.Parse()
}

func initializeSingleton() {
	db, err := databases.NewDBConnection()
	if err != nil {
		panic(err)
	}

	redis, err := redisFactory.NewRedisClient()
	if err != nil {
		panic(err)
	}

	var opensearch *opensearchapi.Client
	if config.OpensearchHost != "" && config.OpensearchPassword != "" {
		opensearch, err = databases.NewOpenSearchConnection()
		if err != nil {
			log.Printf("warn: opensearch connection failed: %v", err)
		}
	} else {
		log.Println("opensearch skipped: OPENSEARCH_HOST or OPENSEARCH_PASSWORD not set")
	}

	httpClient := integrations.NewHttpClient()

	singleton.Init(httpClient, db, redis, opensearch)
	redisCache = redisServices.NewRedisCacheService(redis)

	// Single wiring point for KMS + DEK provider + blind indexer, fails
	// fast (like the required deps above) on missing crypto env or
	// LocalKMS in production.
	cryptoProvider, cryptoBidx = crypto.NewFromConfig(db)

	log.Println("singletons initialized")
}

func initializeRouter() {
	router = gin.New()
	router.ContextWithFallback = true

	gin.SetMode(config.AppGinMode)

	corsConfig := cors.Config{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}

	router.Use(gin.Recovery())
	router.Use(middlewares.LoggingMiddleware())
	router.Use(cors.New(corsConfig))
	router.Use(middlewares.ExceptionMiddleware())
}

func runnerMigration() {
	if *flagMigration != "true" {
		return
	}
	if *execMigration == "create" {
		migration.Create(nil, *migrationFileName)
		os.Exit(0)
	}
	migration.Run(singleton.PostgresSingleton(), *execMigration)
	os.Exit(0)
}

func runnerAutoMigrate() {
	if *autoMigrateFlag != "true" {
		return
	}
	if err := migration.AutoMigrate(singleton.PostgresSingleton()); err != nil {
		log.Fatal(err)
	}
	log.Println("automigrate completed")
	os.Exit(0)
}

func runnerSeeder() {
	if *flagSeeder != "true" {
		return
	}
	var classes []string
	if *seederTarget != "" {
		classes = strings.Split(*seederTarget, ",")
	}
	if err := seeder.Run(singleton.PostgresSingleton(), classes); err != nil {
		log.Fatal(err)
	}
	os.Exit(0)
}

func initializeJobs() {
	log.Println("jobs initialized")
}

func initializeSchedulers() {
	log.Println("schedulers initialized")
}

func initializeRepositories() {
	customerQueryRepository = customerRepositories.NewCustomerQueryRepository(singleton.PostgresSingleton(), cryptoProvider, cryptoBidx)
	customerStoreRepository = customerRepositories.NewCustomerStoreRepository(singleton.PostgresSingleton(), cryptoProvider, cryptoBidx)
	log.Println("repositories initialized")
}

func initializeServices() {
	customerService = customerServices.NewCustomerService(customerQueryRepository, customerStoreRepository)
	log.Println("services initialized")
}

func initializeControllers() {
	healthController.NewHealthController(router)
	customerController.NewCustomerController(router, customerService)
	log.Println("controllers initialized")
}

func initializeHttpServer() {
	srv := &http.Server{
		Addr:    ":" + config.AppPort,
		Handler: router,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("starting server on port %s", config.AppPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("failed to start server: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("shutting down server...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("server forced to shutdown: %v", err)
	}

	log.Println("server stopped")
}
