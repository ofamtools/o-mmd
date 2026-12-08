package workspace

import (
	"context"

	"ofam.dev/o-mmd/subsystems/values"
)

var instances values.Named[*Workspace]

func Register(key string, instance *Workspace) error { return instances.Register(key, instance) }
func Get(key string) (*Workspace, bool)              { return instances.Get(key) }
func Remove(key string) (*Workspace, bool)           { return instances.Remove(key) }
func Keys() []string                                 { return instances.Keys() }

func Open(ctx context.Context, session Session) error { return defaultInstance().Open(ctx, session) }
func Dispatch(event values.Event) error               { return defaultInstance().Dispatch(event) }
func Close() error                                    { return defaultInstance().Close() }

func defaultInstance() *Workspace {
	if instance, ok := Get("default"); ok {
		return instance
	}
	return &Workspace{}
}
