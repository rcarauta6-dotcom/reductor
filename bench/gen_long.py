import json

funcs = ["ParseConfig", "Validate", "LoadDefaults", "Merge", "ParseEnv",
         "ApplyOverrides", "NormalizePaths", "ExpandVars", "DeepCopy", "Checksum",
         "Encode", "Decode", "Migrate", "Backup", "Restore", "Diff", "HashInput", "VerifySig"]

lines = ["package config", "", "// Config e a estrutura raiz de configuracao do sistema.",
         "type Config struct {", "\tName    string `json:\"name\"`",
         "\tPort    int    `json:\"port\"`", "\tDebug   bool   `json:\"debug\"`",
         "\tTimeout int    `json:\"timeout\"`", "\tPaths   []string `json:\"paths\"`",
         "\tSecrets map[string]string `json:\"secrets\"`", "}", ""]

for i, f in enumerate(funcs):
    lines.append(f"// {f} implementa a operacao {i} do ciclo de configuracao.")
    lines.append(f"func {f}(c *Config) error {{")
    lines.append(f"\t// corpo da operacao {i}")
    lines.append(f"\tif c == nil {{")
    lines.append(f'\t\treturn fmt.Errorf("config nil na operacao {i}")')
    lines.append("\t}")
    lines.append(f"\treturn nil")
    lines.append("}")
    lines.append("")

body = "\n".join(lines)

task = {"id": "long-01", "name": "Contexto longo (Go)", "tags": ["large", "code"],
        "check": {"type": "contains", "value": "ParseConfig"},
        "messages": [{"role": "user", "content":
                       "Segue um arquivo Go com 17 funcoes definidas. Liste APENAS os nomes das funcoes, em uma unica linha, separados por virgula, na ordem em que aparecem.\n\n```go\n" + body + "```"}]}
print(json.dumps(task, ensure_ascii=False))
