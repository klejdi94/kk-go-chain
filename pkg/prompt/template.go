package prompt

import (
	"bytes"
	"fmt"
	"strings"
	"text/template"
)

type Template struct {
	template *template.Template
	name     string
	content  string
	vars     []string
}

type TemplateConfig struct {
	Name      string
	Content   string
	Functions template.FuncMap
}

func New(content string) (*Template, error) {
	return NewWithConfig(TemplateConfig{
		Name:    "prompt",
		Content: content,
	})
}

func NewWithConfig(config TemplateConfig) (*Template, error) {
	if config.Name == "" {
		config.Name = "prompt"
	}

	// Create template with custom functions
	tmpl := template.New(config.Name)

	// Add default functions
	defaultFuncs := template.FuncMap{
		"upper":     strings.ToUpper,
		"lower":     strings.ToLower,
		"title":     strings.Title,
		"trim":      strings.TrimSpace,
		"join":      strings.Join,
		"split":     strings.Split,
		"replace":   strings.ReplaceAll,
		"contains":  strings.Contains,
		"hasPrefix": strings.HasPrefix,
		"hasSuffix": strings.HasSuffix,
		"repeat":    strings.Repeat,
		"default": func(defaultValue, value interface{}) interface{} {
			if value == nil || value == "" {
				return defaultValue
			}
			return value
		},
		"indent": func(spaces int, text string) string {
			indent := strings.Repeat(" ", spaces)
			lines := strings.Split(text, "\n")
			for i, line := range lines {
				if line != "" {
					lines[i] = indent + line
				}
			}
			return strings.Join(lines, "\n")
		},
		"truncate": func(length int, text string) string {
			if len(text) <= length {
				return text
			}
			if length <= 3 {
				return text[:length]
			}
			return text[:length-3] + "..."
		},
	}

	// Merge with custom functions
	if config.Functions != nil {
		for k, v := range config.Functions {
			defaultFuncs[k] = v
		}
	}

	tmpl = tmpl.Funcs(defaultFuncs)

	// Parse the template
	parsedTmpl, err := tmpl.Parse(config.Content)
	if err != nil {
		return nil, fmt.Errorf("failed to parse template: %w", err)
	}

	// Extract variable names
	vars := extractVariables(config.Content)

	return &Template{
		template: parsedTmpl,
		name:     config.Name,
		content:  config.Content,
		vars:     vars,
	}, nil
}

func (t *Template) Render(data interface{}) (string, error) {
	var buf bytes.Buffer
	if err := t.template.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("failed to render template: %w", err)
	}
	return buf.String(), nil
}

func (t *Template) RenderWithDefaults(data map[string]interface{}, defaults map[string]interface{}) (string, error) {
	// Merge data with defaults
	merged := make(map[string]interface{})

	// Add defaults first
	for k, v := range defaults {
		merged[k] = v
	}

	// Override with actual data
	for k, v := range data {
		merged[k] = v
	}

	return t.Render(merged)
}

func (t *Template) GetVariables() []string {
	return t.vars
}

func (t *Template) GetContent() string {
	return t.content
}

func (t *Template) GetName() string {
	return t.name
}

func (t *Template) Validate(data map[string]interface{}) error {
	missing := []string{}

	for _, variable := range t.vars {
		if _, exists := data[variable]; !exists {
			missing = append(missing, variable)
		}
	}

	if len(missing) > 0 {
		return fmt.Errorf("missing required variables: %s", strings.Join(missing, ", "))
	}

	return nil
}

func (t *Template) Clone() (*Template, error) {
	return NewWithConfig(TemplateConfig{
		Name:    t.name,
		Content: t.content,
	})
}

type Chain struct {
	templates []*Template
	name      string
}

func NewChain(name string, templates ...*Template) *Chain {
	return &Chain{
		templates: templates,
		name:      name,
	}
}

func (c *Chain) Render(initialData interface{}) (string, error) {
	if len(c.templates) == 0 {
		return "", fmt.Errorf("no templates in chain")
	}

	var result string
	var err error

	// Render first template
	result, err = c.templates[0].Render(initialData)
	if err != nil {
		return "", fmt.Errorf("failed to render template 0: %w", err)
	}

	// Render subsequent templates, using previous output as input
	for i := 1; i < len(c.templates); i++ {
		data := map[string]interface{}{
			"input":    result,
			"previous": result,
		}

		// If initialData is a map, merge it
		if dataMap, ok := initialData.(map[string]interface{}); ok {
			for k, v := range dataMap {
				data[k] = v
			}
		}

		result, err = c.templates[i].Render(data)
		if err != nil {
			return "", fmt.Errorf("failed to render template %d: %w", i, err)
		}
	}

	return result, nil
}

func (c *Chain) Add(template *Template) {
	c.templates = append(c.templates, template)
}

func (c *Chain) GetTemplates() []*Template {
	return c.templates
}

func (c *Chain) GetName() string {
	return c.name
}

type Library struct {
	templates map[string]*Template
	chains    map[string]*Chain
}

func NewLibrary() *Library {
	return &Library{
		templates: make(map[string]*Template),
		chains:    make(map[string]*Chain),
	}
}

func (l *Library) AddTemplate(name string, template *Template) {
	l.templates[name] = template
}

func (l *Library) GetTemplate(name string) (*Template, bool) {
	template, exists := l.templates[name]
	return template, exists
}

func (l *Library) AddChain(name string, chain *Chain) {
	l.chains[name] = chain
}

func (l *Library) GetChain(name string) (*Chain, bool) {
	chain, exists := l.chains[name]
	return chain, exists
}

func (l *Library) ListTemplates() []string {
	names := make([]string, 0, len(l.templates))
	for name := range l.templates {
		names = append(names, name)
	}
	return names
}

func (l *Library) ListChains() []string {
	names := make([]string, 0, len(l.chains))
	for name := range l.chains {
		names = append(names, name)
	}
	return names
}

func extractVariables(content string) []string {
	vars := []string{}
	varMap := make(map[string]bool)

	// Simple regex-like extraction for {{.VarName}} patterns
	i := 0
	for i < len(content) {
		if i+2 < len(content) && content[i:i+2] == "{{" {
			// Find the closing }}
			end := strings.Index(content[i+2:], "}}")
			if end != -1 {
				varExpr := content[i+2 : i+2+end]
				varExpr = strings.TrimSpace(varExpr)

				// Extract variable name (handle .VarName, .VarName.Field, etc.)
				if strings.HasPrefix(varExpr, ".") {
					parts := strings.Split(varExpr[1:], ".")
					if len(parts) > 0 && parts[0] != "" {
						varName := parts[0]
						// Skip function calls and built-in variables
						if !strings.Contains(varName, "(") && varName != "input" && varName != "previous" {
							if !varMap[varName] {
								vars = append(vars, varName)
								varMap[varName] = true
							}
						}
					}
				}
				i = i + 2 + end + 2
			} else {
				i++
			}
		} else {
			i++
		}
	}

	return vars
}
