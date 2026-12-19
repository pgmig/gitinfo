
### Main Options

| Name | ENV | Type | Default | Description |
|------|-----|------|---------|-------------|
| version              | -                    | bool | `false` | Show version and exit |
| config_gen           | CONFIG_GEN           | ,json,md,mk |  | Generate and print config definition in given format and exit (default: '', means skip) |
| config_dump          | CONFIG_DUMP          | string |  | Dump config dest filename |
| all                  | -                    | bool | `false` | Process immediate non-hidden package directories under root |
| stdout               | -                    | bool | `false` | Print one JSON object per package without writing files |
|                      | -                    | []string |  | Package paths relative to root |

### Logging Options

| Name | ENV | Type | Default | Description |
|------|-----|------|---------|-------------|
| debug                | DEBUG                | bool | `false` | Show debug info |
| format               | FORMAT               | ,text,json |  | Output format (default: '', means use text if DEBUG) |
| time_format          | TIME_FORMAT          | string | `2006-01-02 15:04:05.000` | Time format for text output |
| dest                 | DEST                 | string |  | Log destination (default: '', means STDERR) |

### Package Options

| Name | ENV | Type | Default | Description |
|------|-----|------|---------|-------------|
| root                 | -                    | string | `.` | Directory containing packages |
| file                 | -                    | string | `gitinfo.json` | Metadata filename within each package |
| gitbin               | -                    | string | `git` | Git executable |
