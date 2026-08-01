package dtos

import "github.com/gin-gonic/gin"

type CustomerEmailSearchQueryDto struct {
	Email string `form:"email" binding:"required,email"`
}

func AssignCustomerEmailSearchQueryDto(c *gin.Context) *CustomerEmailSearchQueryDto {
	q := &CustomerEmailSearchQueryDto{}
	if err := c.ShouldBindQuery(q); err != nil {
		panic(gin.Error{Err: err, Type: gin.ErrorTypeBind})
	}
	return q
}
