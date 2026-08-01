package dtos

import "github.com/gin-gonic/gin"

type CustomerPhoneSearchQueryDto struct {
	Phone string `form:"phone" binding:"required"`
}

func AssignCustomerPhoneSearchQueryDto(c *gin.Context) *CustomerPhoneSearchQueryDto {
	q := &CustomerPhoneSearchQueryDto{}
	if err := c.ShouldBindQuery(q); err != nil {
		panic(gin.Error{Err: err, Type: gin.ErrorTypeBind})
	}
	return q
}
