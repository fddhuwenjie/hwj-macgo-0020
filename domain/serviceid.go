package domain

import (
	"fmt"
	"strings"
)

// ServiceID 是服务标识值对象，不可变。
type ServiceID struct {
	value string
}

// NewServiceID 创建服务标识，校验格式。
func NewServiceID(value string) (ServiceID, error) {
	value = strings.TrimSpace(value)
	value = strings.ToLower(value)
	if value == "" {
		return ServiceID{}, ErrInvalidServiceID
	}
	if len(value) > 128 {
		return ServiceID{}, fmt.Errorf("%w: 长度超过128", ErrInvalidServiceID)
	}
	if strings.ContainsAny(value, "\n\r\t") {
		return ServiceID{}, fmt.Errorf("%w: 含非法字符", ErrInvalidServiceID)
	}
	return ServiceID{value: value}, nil
}

// MustNewServiceID 创建服务标识，失败时 panic。
func MustNewServiceID(value string) ServiceID {
	id, err := NewServiceID(value)
	if err != nil {
		panic(err)
	}
	return id
}

// String 返回标识字符串。
func (id ServiceID) String() string {
	return id.value
}

// IsZero 判断是否为零值。
func (id ServiceID) IsZero() bool {
	return id.value == ""
}

// Equal 判断两个标识是否相等。
func (id ServiceID) Equal(other ServiceID) bool {
	return id.value == other.value
}

// Copy 返回深拷贝（值类型直接复制）。
func (id ServiceID) Copy() ServiceID {
	return id
}
