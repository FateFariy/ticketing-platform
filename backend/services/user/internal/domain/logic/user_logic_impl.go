package logic

import (
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/auth/tokenstore"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/adapter"
)

// UserLogicImpl 组合实现：内嵌账号认证、账号信息、购票人、收藏四个角色实现，自身不含业务分支
type UserLogicImpl struct {
	UserAuthLogic
	UserInfoLogic
	TicketUserLogic
	WishlistLogic
}

// 编译期断言：实现组合接口
var _ UserLogic = (*UserLogicImpl)(nil)

// NewUserLogic 构造组合领域服务；收藏角色由装配层显式注入仓储与节目查询端口
func NewUserLogic(repo adapter.UserRepository, wishlistRepo adapter.WishlistRepository,
	programs adapter.ProgramQueryClient, store adapter.LoginStateStore,
	tokens tokenstore.Store, secret string, expire time.Duration, refreshSecret string, refreshExpire time.Duration) UserLogic {
	return &UserLogicImpl{
		UserAuthLogic:   NewUserAuthLogicImpl(repo, store, tokens, secret, expire, refreshSecret, refreshExpire),
		UserInfoLogic:   NewUserInfoLogicImpl(repo),
		TicketUserLogic: NewTicketUserLogicImpl(repo),
		WishlistLogic:   NewWishlistLogicImpl(wishlistRepo, programs),
	}
}
