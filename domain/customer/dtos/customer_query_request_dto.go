package dtos

import (
	"github.com/gin-gonic/gin"

	infradtos "go-service/infrastructure/dtos"
)

type CustomerQueryRequestDto struct {
	infradtos.PaginationQueryRequestDto
	Status string `form:"status"`
}

func AssignCustomerQueryRequestDto(c *gin.Context) *CustomerQueryRequestDto {
	q := &CustomerQueryRequestDto{}
	if err := c.ShouldBindQuery(q); err != nil {
		panic(gin.Error{Err: err, Type: gin.ErrorTypeBind})
	}
	return q
}
