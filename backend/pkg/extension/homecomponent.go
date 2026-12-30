// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package extension

import (
	"context"
	"time"
)

// HomeComponent describes one source of Home content or an existing background operation.
// Its stable identity is the extension name followed by a dot and the component name.
type HomeComponent interface {
	Definition() HomeDefinition
}

// HomeDefinition scope is personal, owner, company or connection. A component declares
// the capabilities it implements. Jobs and subscriptions use the names of
// existing handlers. Content, tasks, review, settings, actions, cache and
// tools describe optional interfaces. Actions reference admitted tools.
type HomeDefinition struct {
	Name         Name
	Version      int
	Object       string
	Scope        string
	Capabilities []string
	Binding      HomeBinding
	Inputs       []HomeInput
	Outputs      []HomePort
}

// HomeBinding points to a handler the unit already runs.
type HomeBinding struct {
	Kind string
	Name string
}

// HomePort gives a result a version and a unit so consumers can check compatibility.
type HomePort struct {
	Name    Name
	Version int
	Unit    Name
}

// HomeInput names the producing component. An optional input must name a safe fallback.
type HomeInput struct {
	From     string
	Port     HomePort
	Optional bool
	Fallback string
}

// A HomeProcessor describes a handler already registered by the same unit.
// It cannot start a job or mark itself as a mandatory safeguard.
type HomeProcessor interface {
	HomeComponent
	Activation() HomeActivation
	Diagnostics() []HomeOutcome
}

// HomeActivation lets handlers retain their existing schedule and default on.
// Resume describes whether the handler uses a checkpoint or the latest state.
type HomeActivation struct {
	Control Name
	Default string
	Resume  string
}

// HomeOutcome identifies which output a diagnostic counts.
type HomeOutcome struct {
	Code Name
	Port Name
}

// HomeRow keeps a stable identity when the displayed text changes.
type HomeRow struct {
	ID     string
	Title  string
	Detail string
}

// HomeReader can read the unit's tables for the current caller. Providers
// must scope their rows to that caller. The read expires with the request.
type HomeReader interface {
	Caller() Caller
	Read(func(HomeQuery) error) error
}

// HomeSettingReader lets a provider discover its display settings on hosts that supply them.
type HomeSettingReader interface {
	HomeReader
	Setting(Name) (string, bool)
}

// HomeQuery restricts content providers to reads during a request.
type HomeQuery interface {
	Query(ctx context.Context, sql string, args ...any) (Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) Row
}

// ContentProvider supplies rows under the current reader's permissions.
type ContentProvider interface {
	Content(context.Context, HomeReader) ([]HomeRow, error)
}

// WorklistTasks identifies rows a unit can contribute to the worklist.
type WorklistTasks interface {
	Tasks(context.Context, Caller) ([]HomeRow, error)
}

// HomeReviewer declares how the unit reviews a row for a caller.
type HomeReviewer interface {
	Review(context.Context, Caller, HomeRow) (HomeRow, error)
}

// HomeSettings declares which choices the reader can change.
type HomeSettings interface {
	SettingsSchema() []HomeSetting
}

// HomeSetting describes one field. Values use canonical decimal integers, local
// HH:MM times or a declared choice. The host binds permissions to the component object.
type HomeSetting struct {
	Name                       Name
	Version                    int
	Type, Unit                 Name
	Min, Max                   int
	Choices                    []string
	Default                    string
	LabelKey, HelpKey          Name
	Scope, Read, Write, Effect string
	Owner                      string
	Preview                    bool
}

// HomeActions names admitted tools that can act on a row.
type HomeActions interface {
	ActionTools() []string
}

// HomeCache bounds how long a result may be reused.
type HomeCache interface {
	CacheLifetime() time.Duration
}

// HomeTools names registered tools available to the component.
type HomeTools interface {
	ToolNames() []string
}

// HomeReporter is available on the Runtime during a bound processor call.
// Counts use the unit declared by the matching output port.
type HomeReporter interface {
	ReportHome(HomeOutcome, int64) error
}
