package modules

import (
	"waypay_dedicated/internal/extensions"
	"waypay_dedicated/internal/modules/employees"
	"waypay_dedicated/internal/modules/people"
	"waypay_dedicated/internal/modules/sales"
	"waypay_dedicated/internal/modules/workspace"
	"waypay_dedicated/sdk"
)

func Builtin() []sdk.Module {
	return ForInstance("", "")
}

func ForInstance(platform, audience string, packages ...extensions.Package) []sdk.Module {
	return []sdk.Module{workspace.New(packages), employees.New(platform, audience), people.New(), sales.New()}
}
