package shell

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

const fileWindows = "windows.yml"

// windowsFile is the data form of data/windows.yml.
type windowsFile struct {
	PowerShell psEntry                `yaml:"powershell"`
	Cmd        cmdEntry               `yaml:"cmd"`
	Variables  map[string]winVarEntry `yaml:"variables"`
}

type psEntry struct {
	Names            []string          `yaml:"names"`
	OperandIsCommand []string          `yaml:"operand_is_command"`
	Params           []psParamEntry    `yaml:"params"`
	Keywords         []string          `yaml:"keywords"`
	CodeRunners      []string          `yaml:"code_runners"`
	Automatic        map[string]string `yaml:"automatic"`
	Constants        []string          `yaml:"constants"`
	Commands         []psCommandEntry  `yaml:"commands"`
}

type psParamEntry struct {
	Name    string   `yaml:"name"`
	Aliases []string `yaml:"aliases"`
	Kind    string   `yaml:"kind"`
}

type psCommandEntry struct {
	Names    []string          `yaml:"names"`
	As       string            `yaml:"as"`
	Switches map[string]string `yaml:"switches"`
	Operands []string          `yaml:"operands"`
	Drop     []string          `yaml:"drop"`
	Quiet    []string          `yaml:"quiet"`
}

type cmdEntry struct {
	Names           []string          `yaml:"names"`
	CommandSwitches []string          `yaml:"command_switches"`
	Switches        []string          `yaml:"switches"`
	Unsupported     []string          `yaml:"unsupported"`
	Prefixes        []string          `yaml:"prefixes"`
	Start           string            `yaml:"start"`
	Commands        []cmdCommandEntry `yaml:"commands"`
}

type cmdCommandEntry struct {
	Names    []string          `yaml:"names"`
	As       string            `yaml:"as"`
	AsWith   map[string]string `yaml:"as_with"`
	Switches map[string]string `yaml:"switches"`
}

type winVarEntry struct {
	Var    string `yaml:"var"`
	Suffix string `yaml:"suffix"`
}

// psParamKind says what a parameter of the PowerShell command line does.
type psParamKind uint8

const (
	psKindCommand psParamKind = iota + 1
	psEncoded
	psFile
	psValue
	psSwitch
)

func psParamKinds() map[string]psParamKind {
	return map[string]psParamKind{
		"command": psKindCommand, "encoded": psEncoded, "file": psFile, "value": psValue, "switch": psSwitch,
	}
}

type psParam struct {
	name    string
	aliases nameSet
	kind    psParamKind
}

// psCommandMap reads a cmdlet as a shell command.
type psCommandMap struct {
	as       string
	switches map[string]string
	operands nameSet
	drop     nameSet
	quiet    nameSet
}

// cmdCommandMap reads a cmd.exe built-in as a shell command.
type cmdCommandMap struct {
	as       string
	asWith   map[string]string
	switches map[string]string
}

// winTables is the compiled form of data/windows.yml. Every key is lower case.
type winTables struct {
	psNames     nameSet
	psOperand   nameSet
	psParams    []psParam
	psKeywords  nameSet
	psRunners   nameSet
	psAutomatic map[string]string
	psConsts    nameSet
	psCommands  map[string]psCommandMap

	cmdNames    nameSet
	cmdCommand  nameSet
	cmdSwitches nameSet
	cmdValued   []string
	cmdUnsupp   nameSet
	cmdPrefixes nameSet
	cmdStart    string
	cmdCommands map[string]cmdCommandMap

	vars map[string]winVarEntry
}

// loadWindows reads, validates and compiles the Windows shell tables.
func loadWindows(fsys fs.FS) (*winTables, error) {
	f, err := decodeStrict[windowsFile](fsys, fileWindows)
	if err != nil {
		return nil, err
	}
	out := &winTables{}
	for _, step := range []func(*windowsFile, *winTables) error{compilePS, compilePSCommands, compileCmd, compileCmdCommands, compileWinVars} {
		if err := step(&f, out); err != nil {
			return nil, fmt.Errorf("%s: %w", fileWindows, err)
		}
	}
	return out, nil
}

// lowerList is wordSet for a list that must be lower case and not empty.
func lowerList(what string, list []string) (nameSet, error) {
	if len(list) == 0 {
		return nil, fmt.Errorf("%s: the list must not be empty", what)
	}
	return buildSet(what, list, func(s string) bool { return validWord(s) && s == strings.ToLower(s) })
}

func compilePS(f *windowsFile, out *winTables) error {
	p := f.PowerShell
	var err error
	if out.psNames, err = lowerList("powershell names", p.Names); err != nil {
		return err
	}
	if out.psOperand, err = buildSet("powershell operand_is_command", p.OperandIsCommand, func(s string) bool { return out.psNames[s] }); err != nil {
		return err
	}
	if out.psKeywords, err = lowerList("powershell keywords", p.Keywords); err != nil {
		return err
	}
	if out.psRunners, err = lowerList("powershell code_runners", p.CodeRunners); err != nil {
		return err
	}
	if out.psConsts, err = lowerList("powershell constants", p.Constants); err != nil {
		return err
	}
	out.psAutomatic = map[string]string{}
	for k, v := range p.Automatic {
		if k != strings.ToLower(k) || !validName(v) {
			return fmt.Errorf("powershell automatic: malformed entry %q", k)
		}
		out.psAutomatic[k] = v
	}
	out.psParams, err = compilePSParams(p.Params)
	return err
}

func compilePSParams(list []psParamEntry) ([]psParam, error) {
	if len(list) == 0 {
		return nil, errors.New("powershell params: the list must not be empty")
	}
	kinds := psParamKinds()
	seen := nameSet{}
	out := make([]psParam, 0, len(list))
	for _, e := range list {
		kind, ok := kinds[e.Kind]
		if !ok || seen[e.Name] || !validWord(e.Name) || e.Name != strings.ToLower(e.Name) {
			return nil, fmt.Errorf("powershell params: malformed or duplicate entry %q", e.Name)
		}
		seen[e.Name] = true
		aliases, err := buildSet("powershell params "+e.Name+" aliases", e.Aliases, validWord)
		if err != nil {
			return nil, err
		}
		out = append(out, psParam{name: e.Name, aliases: aliases, kind: kind})
	}
	return out, nil
}

func compilePSCommands(f *windowsFile, out *winTables) error {
	out.psCommands = map[string]psCommandMap{}
	for _, e := range f.PowerShell.Commands {
		what := "powershell commands " + e.As
		m, err := compilePSCommand(what, e)
		if err != nil {
			return err
		}
		if err := addNames(what, e.Names, func(n string) bool {
			_, dup := out.psCommands[n]
			out.psCommands[n] = m
			return dup
		}); err != nil {
			return err
		}
	}
	return nil
}

func compilePSCommand(what string, e psCommandEntry) (psCommandMap, error) {
	m := psCommandMap{as: e.As, switches: e.Switches}
	if !validWord(e.As) {
		return m, fmt.Errorf("%s: malformed as", what)
	}
	if err := checkPairs(what+" switches", e.Switches, func(k string) bool { return k == strings.ToLower(k) && validWord(k) }, validFlag); err != nil {
		return m, err
	}
	var err error
	if m.operands, err = lowerList(what+" operands", e.Operands); err != nil {
		return m, err
	}
	if m.drop, err = buildSet(what+" drop", e.Drop, validWord); err != nil {
		return m, err
	}
	m.quiet, err = buildSet(what+" quiet", e.Quiet, validWord)
	return m, err
}

// checkPairs validates the keys and values of a map.
func checkPairs(what string, pairs map[string]string, key, val func(string) bool) error {
	for k, v := range pairs {
		if !key(k) || !val(v) {
			return fmt.Errorf("%s: malformed entry %q", what, k)
		}
	}
	return nil
}

// addNames registers every name with add, which reports a name it already had.
func addNames(what string, names []string, add func(string) bool) error {
	set, err := lowerList(what+" names", names)
	if err != nil {
		return err
	}
	for n := range set {
		if add(n) {
			return fmt.Errorf("%s: %q appears in more than one entry", what, n)
		}
	}
	return nil
}

func validSlash(s string) bool {
	return validWord(s) && len(s) > 1 && s[0] == '/' && s == strings.ToLower(s)
}

func compileCmd(f *windowsFile, out *winTables) error {
	c := f.Cmd
	var err error
	if out.cmdNames, err = lowerList("cmd names", c.Names); err != nil {
		return err
	}
	if out.cmdCommand, err = buildSet("cmd command_switches", c.CommandSwitches, validSlash); err != nil {
		return err
	}
	if len(out.cmdCommand) == 0 {
		return errors.New("cmd command_switches: the list must not be empty")
	}
	if out.cmdSwitches, err = buildSet("cmd switches", c.Switches, validSlash); err != nil {
		return err
	}
	for s := range out.cmdSwitches {
		if strings.HasSuffix(s, ":") {
			out.cmdValued = append(out.cmdValued, s)
		}
	}
	return compileCmdWords(c, out)
}

func compileCmdWords(c cmdEntry, out *winTables) error {
	var err error
	if out.cmdUnsupp, err = lowerList("cmd unsupported", c.Unsupported); err != nil {
		return err
	}
	if out.cmdPrefixes, err = lowerList("cmd prefixes", c.Prefixes); err != nil {
		return err
	}
	out.cmdStart = c.Start
	if !validWord(c.Start) || c.Start != strings.ToLower(c.Start) {
		return fmt.Errorf("cmd start: malformed %q", c.Start)
	}
	return nil
}

func compileCmdCommands(f *windowsFile, out *winTables) error {
	out.cmdCommands = map[string]cmdCommandMap{}
	for _, e := range f.Cmd.Commands {
		what := "cmd commands " + e.As
		if !validWord(e.As) {
			return fmt.Errorf("%s: malformed as", what)
		}
		if err := checkPairs(what+" switches", e.Switches, validSlash, validFlag); err != nil {
			return err
		}
		if err := checkPairs(what+" as_with", e.AsWith, validSlash, validWord); err != nil {
			return err
		}
		m := cmdCommandMap{as: e.As, asWith: e.AsWith, switches: e.Switches}
		if err := addNames(what, e.Names, func(n string) bool {
			_, dup := out.cmdCommands[n]
			out.cmdCommands[n] = m
			return dup
		}); err != nil {
			return err
		}
	}
	return nil
}

func compileWinVars(f *windowsFile, out *winTables) error {
	out.vars = map[string]winVarEntry{}
	for k, v := range f.Variables {
		if k != strings.ToLower(k) || !validName(v.Var) || (v.Suffix != "" && !strings.HasPrefix(v.Suffix, "/")) {
			return fmt.Errorf("variables: malformed entry %q", k)
		}
		out.vars[k] = v
	}
	if len(out.vars) == 0 {
		return errors.New("variables: the table is empty")
	}
	return nil
}

// winShell says which Windows shell a command name is.
type winShell uint8

const (
	winNone winShell = iota
	winPowerShell
	winCmd
)

// winName folds a command word the way Windows compares program names:
// without the directory, without case and without a ".exe" suffix.
func winName(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	return strings.TrimSuffix(strings.ToLower(name), ".exe")
}

// lookup returns the Windows shell a command name runs, and its folded name.
func (t *winTables) lookup(name string) (winShell, string) {
	n := winName(name)
	switch {
	case t.psNames[n]:
		return winPowerShell, n
	case t.cmdNames[n]:
		return winCmd, n
	}
	return winNone, n
}
