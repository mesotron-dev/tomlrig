# Security Policy

## Supported Versions

| Version | Supported |
| :--- | :--- |
| `0.1.x` | Yes |

## Reporting a Vulnerability

Do not open public issues for security vulnerabilities. Report them privately to:

- **Email:** `security@mesotron.dev`

Include the `tomlrig` version, a minimal Go or TOML reproducer, and the observed impact. You can expect an initial acknowledgment within 3 business days.

## Scope Notes

- `tomlrig.Open` does not confine directory traversal; use `os.OpenRoot` with `tomlrig.Parse` for relative or untrusted filenames.
- Inputs are capped at `MaxConfigBytes` (1 MiB) and validated as UTF-8 before parsing.
