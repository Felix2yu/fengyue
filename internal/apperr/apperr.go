// Package apperr 定义可在 HTTP 层安全展示给用户的校验错误。
// 请求参数非法、业务规则不满足等属于此类；数据库或 IO 故障不属于。
package apperr

import (
	"errors"
	"fmt"
)

// Validation 表示请求参数或业务规则校验失败，文案面向用户。
type Validation struct{ msg string }

func (e *Validation) Error() string { return e.msg }

// New 构造一条校验错误。
func New(msg string) error { return &Validation{msg: msg} }

// Errorf 构造一条带格式化的校验错误。
func Errorf(format string, args ...any) error {
	return &Validation{msg: fmt.Sprintf(format, args...)}
}

// IsValidation 判断 err 是否为校验错误。
func IsValidation(err error) bool {
	var v *Validation
	return errors.As(err, &v)
}
