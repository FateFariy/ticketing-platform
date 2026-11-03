package infra

import (
	"context"
	"fmt"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// MySQLConf MySQL 配置
type MySQLConf struct {
	Addr     string `json:",default=127.0.0.1:3306"`
	Username string `json:",optional"`
	Password string `json:",optional"`
	DbName   string
}

// NewMySQL 按配置创建 MySQL GORM 连接DSN 内部拼装（utf8mb4 / parseTime / loc=Local）
func NewMySQL(c MySQLConf) *gorm.DB {
	dsn := fmt.Sprintf("%s:%s@tcp(%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		c.Username, c.Password, c.Addr, c.DbName)
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		NamingStrategy: schema.NamingStrategy{SingularTable: true},
	})
	if err != nil {
		panic(fmt.Sprintf("infra: gorm.Open %s/%s: %v", c.Addr, c.DbName, err))
	}
	// 连接池参数（唯一合法的 sql.DB 访问路径：gorm.DB.DB()）
	sqlDB, err := db.DB()
	if err != nil {
		panic(fmt.Sprintf("infra: gorm.DB: %v", err))
	}
	sqlDB.SetMaxOpenConns(100)
	sqlDB.SetMaxIdleConns(20)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err = sqlDB.PingContext(ctx); err != nil {
		panic(fmt.Sprintf("infra: mysql ping %s/%s: %v", c.Addr, c.DbName, err))
	}
	return db
}

// SqlCloser 把 *gorm.DB 包装成 LifecycleComponent，供 Server 组件列表使用
// 返回 nil 若 db 为 nil
func SqlCloser(db *gorm.DB) LifecycleComponent {
	if db == nil {
		return nil
	}
	sqlDB, _ := db.DB()
	if sqlDB == nil {
		return nil
	}
	return CloserComponent(sqlDB)
}
