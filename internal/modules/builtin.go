package modules

import (
	"waypay_dedicated/internal/modules/persons"
	"waypay_dedicated/sdk"
)

func Builtin() []sdk.Module {
	return []sdk.Module{persons.New()}
}
