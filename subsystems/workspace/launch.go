package workspace

import (
	"io"

	"ofam.dev/o-mmd/subsystems/values"
)

// Launch carries the streams and initial view choices for a session.
type Launch struct {
	input          io.Reader
	writer         io.Writer
	errWriter      io.Writer
	theme          string
	split, outline bool
	smoke, dump    bool
	size           values.Size
	command        values.Event
	commandWriter  CommandWriter
}

func NewLaunch(input io.Reader, output io.Writer) Launch {
	return Launch{input: input, writer: output}
}

func (l Launch) WithErrorOutput(errOutput io.Writer) Launch {
	l.errWriter = errOutput
	return l
}

func (l Launch) WithView(theme string, split, outline bool) Launch {
	l.theme, l.split, l.outline = theme, split, outline
	return l
}

func (l Launch) WithSmoke(size values.Size, dump bool) Launch {
	l.smoke, l.dump = true, dump
	l.size = size
	if l.size.Width <= 0 {
		l.size.Width = 120
	}
	if l.size.Height <= 0 {
		l.size.Height = 36
	}
	return l
}

func (l Launch) Input() io.Reader       { return l.input }
func (l Launch) Output() io.Writer      { return l.writer }
func (l Launch) ErrorOutput() io.Writer { return l.errWriter }
func (l Launch) Theme() string          { return l.theme }
func (l Launch) Split() bool            { return l.split }
func (l Launch) Outline() bool          { return l.outline }
func (l Launch) Smoke() bool            { return l.smoke }
func (l Launch) Size() values.Size      { return l.size }
func (l Launch) Dump() bool             { return l.dump }

func (l Launch) WithCommand(command values.Event) Launch {
	l.command = command
	return l
}

func (l Launch) WithCommandWriter(writer CommandWriter) Launch {
	l.commandWriter = writer
	return l
}

func (l Launch) Command() values.Event        { return l.command }
func (l Launch) CommandWriter() CommandWriter { return l.commandWriter }
