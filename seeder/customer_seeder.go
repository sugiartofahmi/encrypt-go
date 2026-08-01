package seeder

import (
	"context"
	"encoding/json"
	"log"
	"os"

	customerRepositories "go-service/domain/customer/repositories"
	"go-service/entities"
	"go-service/infrastructure/crypto"

	"gorm.io/gorm"
)

type CustomerSeeder struct{}

func NewCustomerSeeder() *CustomerSeeder {
	return &CustomerSeeder{}
}

// Handle deliberately goes through CustomerStoreRepository.Create (not a
// direct db.Create like UserSeeder) so encrypt + blind index + token
// generation actually get exercised, not just an empty row that passes
// migration but never touches the crypto path.
func (s *CustomerSeeder) Handle(db *gorm.DB) error {
	data, err := os.ReadFile("seeder/files/customers.json")
	if err != nil {
		return err
	}

	var rows []struct {
		FullName    string `json:"full_name"`
		Email       string `json:"email"`
		Phone       string `json:"phone"`
		Address     string `json:"address"`
		DateOfBirth string `json:"date_of_birth"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return err
	}

	keys, bidx := crypto.NewFromConfig(db)
	store := customerRepositories.NewCustomerStoreRepository(db, keys, bidx)
	ctx := crypto.WithActor(context.Background(), "seeder")

	inserted := 0
	for _, row := range rows {
		func() {
			defer func() {
				if r := recover(); r != nil {
					log.Printf("CustomerSeeder: skip %q: %v", row.Email, r)
				}
			}()
			customer := &entities.CustomerEntity{
				FullName:    row.FullName,
				Email:       row.Email,
				Phone:       row.Phone,
				Address:     row.Address,
				DateOfBirth: row.DateOfBirth,
			}
			store.Create(ctx, customer)
			inserted++
		}()
	}

	log.Printf("CustomerSeeder: inserted %d customers", inserted)
	return nil
}
