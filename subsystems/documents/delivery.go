package documents

import (
	"ofam.dev/o-mmd/subsystems/formats"
	"ofam.dev/o-mmd/subsystems/values"
)

// Delivery executes a pure export plan through the document boundary.
type Delivery struct {
	plan formats.ExportPlan
	core *engine
}

func newDelivery(core *engine, plan formats.ExportPlan) Delivery {
	return Delivery{plan: plan, core: core}
}

func (d Delivery) Deliver() (values.Delivery, error) { return d.core.deliver(d.plan) }
