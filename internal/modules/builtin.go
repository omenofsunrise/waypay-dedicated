package modules

import (
	"waypay_dedicated/internal/extensions"
	"waypay_dedicated/internal/modules/employees"
	"waypay_dedicated/internal/modules/installments"
	"waypay_dedicated/internal/modules/persons"
	"waypay_dedicated/internal/modules/workspace"
	"waypay_dedicated/sdk"
)

func Builtin() []sdk.Module {
	return ForInstance("", "")
}

func ForInstance(platform, audience string, packages ...extensions.Package) []sdk.Module {
	return []sdk.Module{workspace.New(packages), persons.New(), installments.New(), employees.New(platform, audience)}
}
