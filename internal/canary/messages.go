package canary

import (
	"bytes"
	"fmt"

	"go.yaml.in/yaml/v3"
)

// MsgID identifies a line of human readable text in the embedded catalogue.
type MsgID string

// Message ids used by errors and by [Catalogue.DescribeHit].
const (
	IDConfigInvalid   MsgID = "config.invalid"
	IDFormatsInvalid  MsgID = "formats.invalid"
	IDRandomFailed    MsgID = "random.failed"
	IDKindUnknown     MsgID = "kind.unknown"
	IDSpecName        MsgID = "spec.name"
	IDSpecDir         MsgID = "spec.dir"
	IDSpecDirResolve  MsgID = "spec.dir_resolve"
	IDSpecDirState    MsgID = "spec.dir_state"
	IDPlantExists     MsgID = "plant.exists"
	IDPlantRegistered MsgID = "plant.registered"
	IDPlantLimit      MsgID = "plant.limit"
	IDPlantWrite      MsgID = "plant.write"
	IDPlantIgnore     MsgID = "plant.ignore"
	IDRecordWrite     MsgID = "record.write"
	IDRecordBad       MsgID = "record.bad"
	IDRecordMissing   MsgID = "record.missing"
	IDRecordID        MsgID = "record.id"
	IDRegistryDir     MsgID = "registry.dir"
	IDRegistryRead    MsgID = "registry.read"
	IDRegistryCorrupt MsgID = "registry.corrupt"
	IDRegistryLock    MsgID = "registry.lock"
	IDRemoveRecord    MsgID = "remove.record"
	IDRemoveFile      MsgID = "remove.file"
	IDRemoveIgnore    MsgID = "remove.ignore"
	IDHitDescribe     MsgID = "hit.describe"
	IDHitViewSplit    MsgID = "hit.view_split"
	IDHitViewPercent  MsgID = "hit.view_percent"
	IDHitViewBoth     MsgID = "hit.view_percent_split"
)

// AllMessageIDs lists every id the package uses, for completeness tests.
func AllMessageIDs() []MsgID {
	return []MsgID{
		IDConfigInvalid, IDFormatsInvalid, IDRandomFailed, IDKindUnknown, IDSpecName,
		IDSpecDir, IDSpecDirResolve, IDSpecDirState, IDPlantExists, IDPlantRegistered,
		IDPlantLimit, IDPlantWrite, IDPlantIgnore, IDRecordWrite, IDRecordBad,
		IDRecordMissing, IDRecordID, IDRegistryDir, IDRegistryRead, IDRegistryCorrupt,
		IDRegistryLock, IDRemoveRecord, IDRemoveFile, IDRemoveIgnore, IDHitDescribe,
		IDHitViewSplit, IDHitViewPercent, IDHitViewBoth,
	}
}

// Catalogue maps message ids to format strings.
type Catalogue struct {
	texts map[MsgID]string
}

type catalogueFile struct {
	Messages map[MsgID]string `yaml:"messages"`
}

// LoadCatalogue parses the embedded message catalogue.
func LoadCatalogue() (Catalogue, error) {
	var f catalogueFile
	if err := decodeStrict(messagesYAML, &f); err != nil {
		return Catalogue{}, fmt.Errorf("canary: message catalogue: %w", err)
	}
	return Catalogue{texts: f.Messages}, nil
}

// Text formats the message for id. An unknown id yields the id itself, so a
// missing entry degrades to something searchable instead of an empty string.
func (c Catalogue) Text(id MsgID, args ...any) string {
	format, ok := c.texts[id]
	if !ok {
		return string(id)
	}
	return fmt.Sprintf(format, args...)
}

// decodeStrict decodes YAML and rejects unknown fields.
func decodeStrict(data []byte, out any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("decode yaml: %w", err)
	}
	return nil
}
