package dtos

type CustomerCreateRequestDto struct {
	FullName    string `json:"full_name" binding:"required"`
	Email       string `json:"email" binding:"required,email"`
	Phone       string `json:"phone" binding:"required"`
	Address     string `json:"address"`
	DateOfBirth string `json:"date_of_birth"`
}
