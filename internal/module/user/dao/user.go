package dao

import (
	"gorm.io/gorm"

	"github.com/51open-net/stocknest/internal/module/user"
	"github.com/51open-net/stocknest/internal/module/user/model"
	"github.com/51open-net/stocknest/pkg/db"
)

type userDAO struct {
	*db.BaseDAO[model.User, model.UserFilter]
}

func NewUserDao(dbConn *gorm.DB) user.UserDAO {
	return &userDAO{BaseDAO: db.NewBaseDAO[model.User, model.UserFilter](dbConn)}
}
