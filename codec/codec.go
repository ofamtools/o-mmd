package codec

import (
	"path/filepath"
	"strings"
)

// Mermaid returns the standard Mermaid flowchart codec with C4 %% @zoom support.
func Mermaid() Codec {
	return mermaidCodec{}
}

// OMMD returns the JSONC .ommd codec.
func OMMD() Codec {
	return ommdCodec{}
}

// ForPath selects the codec matching a file path extension (.ommd/.json/.jsonc -> OMMD, otherwise Mermaid).
func ForPath(path string) Codec {
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(path))) {
	case ".ommd", ".json", ".jsonc":
		return OMMD()
	default:
		return Mermaid()
	}
}

// ForFormat looks up a codec by format name or file extension.
func ForFormat(format string) (Codec, bool) {
	norm := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(format), "."))
	switch norm {
	case "mmd", "mermaid":
		return Mermaid(), true
	case "ommd", "json", "jsonc":
		return OMMD(), true
	default:
		return nil, false
	}
}

// DefaultEncodeOptions returns the default Mermaid/OMMD encoding options.
func DefaultEncodeOptions() EncodeOptions {
	return EncodeOptions{
		IncludeZoomDirectives: true,
		IncludeClassDefs:      true,
	}
}
