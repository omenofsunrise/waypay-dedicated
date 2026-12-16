package modules

import (
	"waypay_dedicated/internal/modules/employees"
	"waypay_dedicated/internal/modules/persons"
	"waypay_dedicated/sdk"
)

func Builtin() []sdk.Module {
	return ForInstance("", "")
}

func ForInstance(platform, audience string) []sdk.Module {
	return []sdk.Module{persons.New(), employees.New(platform, audience)}
}
