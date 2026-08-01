package controller

import (
	"net/http"

	customerConstants "go-service/domain/customer/constants"
	"go-service/domain/customer/dtos"
	customerInterfaces "go-service/domain/customer/interfaces"
	"go-service/infrastructure/crypto"
	"go-service/infrastructure/middlewares"
	"go-service/infrastructure/utils"
	"go-service/infrastructure/validators"

	"github.com/gin-gonic/gin"
)

// actor identifies who's calling for crypto_access_log purposes. This PoC
// has no auth layer, so it's a fixed value rather than a JWT claim.
const actor = "customer-api"

type CustomerController struct {
	customerService customerInterfaces.CustomerServiceInterface
}

func NewCustomerController(router *gin.Engine, customerService customerInterfaces.CustomerServiceInterface) {
	controller := &CustomerController{customerService: customerService}

	customerRoute := router.Group("/api/v1/customers")
	customerRoute.GET("", controller.Pagination())
	customerRoute.GET("/search", controller.FindByEmail())
	customerRoute.GET("/search/phone", controller.FindByPhone())
	customerRoute.GET("/:id", controller.Detail())
	customerRoute.POST("", middlewares.ValidateRequestJson[dtos.CustomerCreateRequestDto](), controller.Create())
	customerRoute.PUT("/:id", middlewares.ValidateRequestJson[dtos.CustomerUpdateRequestDto](), controller.Update())
	customerRoute.POST("/:id/shred", controller.Shred())
}

func (c *CustomerController) Pagination() gin.HandlerFunc {
	return func(httpContext *gin.Context) {
		ctx := crypto.WithActor(httpContext.Request.Context(), actor)
		dto := dtos.AssignCustomerQueryRequestDto(httpContext)
		result := c.customerService.Pagination(ctx, dto)
		meta := utils.PaginationMetaBuilder(dto.Page, dto.PerPage, int(result.Count))
		items := dtos.CustomerResponseDtoFromEntities(result.Data)
		response := utils.SuccessResponsePagination(http.StatusOK, customerConstants.CUSTOMER_LIST_SUCCESS, items, *meta)
		httpContext.JSON(http.StatusOK, response)
	}
}

func (c *CustomerController) Detail() gin.HandlerFunc {
	return func(httpContext *gin.Context) {
		ctx := crypto.WithActor(httpContext.Request.Context(), actor)
		id := validators.ValidateUUID(httpContext.Param("id"))
		result := dtos.CustomerResponseDtoFromEntity(c.customerService.Detail(ctx, id))
		response := utils.SuccessResponse(http.StatusOK, customerConstants.CUSTOMER_DETAIL_SUCCESS, result)
		httpContext.JSON(http.StatusOK, response)
	}
}

func (c *CustomerController) Create() gin.HandlerFunc {
	return func(httpContext *gin.Context) {
		ctx := crypto.WithActor(httpContext.Request.Context(), actor)
		dto := httpContext.MustGet(middlewares.RequestBodyJsonKey).(*dtos.CustomerCreateRequestDto)
		result := dtos.CustomerResponseDtoFromEntity(c.customerService.Create(ctx, dto))
		response := utils.SuccessResponse(http.StatusCreated, customerConstants.CUSTOMER_CREATE_SUCCESS, result)
		httpContext.JSON(http.StatusCreated, response)
	}
}

func (c *CustomerController) Update() gin.HandlerFunc {
	return func(httpContext *gin.Context) {
		ctx := crypto.WithActor(httpContext.Request.Context(), actor)
		id := validators.ValidateUUID(httpContext.Param("id"))
		dto := httpContext.MustGet(middlewares.RequestBodyJsonKey).(*dtos.CustomerUpdateRequestDto)
		result := dtos.CustomerResponseDtoFromEntity(c.customerService.Update(ctx, id, dto))
		response := utils.SuccessResponse(http.StatusOK, customerConstants.CUSTOMER_UPDATE_SUCCESS, result)
		httpContext.JSON(http.StatusOK, response)
	}
}

func (c *CustomerController) FindByEmail() gin.HandlerFunc {
	return func(httpContext *gin.Context) {
		ctx := crypto.WithActor(httpContext.Request.Context(), actor)
		dto := dtos.AssignCustomerEmailSearchQueryDto(httpContext)
		found := c.customerService.FindByEmail(ctx, dto.Email)
		var result *dtos.CustomerResponseDto
		if found != nil {
			result = dtos.CustomerResponseDtoFromEntity(found)
		}
		response := utils.SuccessResponse(http.StatusOK, customerConstants.CUSTOMER_SEARCH_SUCCESS, result)
		httpContext.JSON(http.StatusOK, response)
	}
}

func (c *CustomerController) FindByPhone() gin.HandlerFunc {
	return func(httpContext *gin.Context) {
		ctx := crypto.WithActor(httpContext.Request.Context(), actor)
		dto := dtos.AssignCustomerPhoneSearchQueryDto(httpContext)
		found := c.customerService.FindByPhone(ctx, dto.Phone)
		var result *dtos.CustomerResponseDto
		if found != nil {
			result = dtos.CustomerResponseDtoFromEntity(found)
		}
		response := utils.SuccessResponse(http.StatusOK, customerConstants.CUSTOMER_SEARCH_SUCCESS, result)
		httpContext.JSON(http.StatusOK, response)
	}
}

func (c *CustomerController) Shred() gin.HandlerFunc {
	return func(httpContext *gin.Context) {
		ctx := crypto.WithActor(httpContext.Request.Context(), actor)
		id := validators.ValidateUUID(httpContext.Param("id"))
		c.customerService.Shred(ctx, id)
		response := utils.SuccessResponse(http.StatusOK, customerConstants.CUSTOMER_SHRED_SUCCESS, nil)
		httpContext.JSON(http.StatusOK, response)
	}
}
