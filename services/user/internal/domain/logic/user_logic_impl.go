package logic

import (
	"time"

	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/adapter"
)

// UserLogicImpl 组合实现：内嵌账号认证、账号信息、购票人三个角色实现，自身不含业务分支
type UserLogicImpl struct {
	UserAuthLogic
	UserInfoLogic
	TicketUserLogic
}

// 编译期断言：实现组合接口
var _ UserLogic = (*UserLogicImpl)(nil)

// NewUserLogic 构造组合领域服务
func NewUserLogic(repo adapter.UserRepository, store adapter.LoginStateStore, secret string, expire time.Duration) UserLogic {
	return &UserLogicImpl{
		UserAuthLogic:   NewUserAuthLogicImpl(repo, store, secret, expire),
		UserInfoLogic:   NewUserInfoLogicImpl(repo),
		TicketUserLogic: NewTicketUserLogicImpl(repo),
	}
}
