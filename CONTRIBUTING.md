# Contributing

Contributions to **OpenPod** are welcome. Please keep the following guidelines in mind before opening a pull request:

1. **Developer Certificate of Origin (DCO):** Every commit must include a `Signed-off-by:` trailer certifying that you have the right to submit the contribution under the MIT license (`git commit -s`). See [developercertificate.org](https://developercertificate.org/).
2. **Zero external Go dependencies:** Keep both `openpod` and `fleet` (`openpod-fleet`) buildable with the Go standard library only (`CGO_ENABLED=0`) and embedded web assets.
3. **Never commit private data or secrets:** Keep TLS certificates/keys, MQTT credentials, calendar URLs, device serials, factory MAC addresses, personal LAN IPs, and compiled binaries out of git.
4. **Verify cross-compilation:** Run `go vet ./...` and verify static ARM64 builds for both `.` and `./fleet` before submitting.
5. **Line endings:** Use LF (`\n`) for Go, shell, systemd unit, web, YAML, and Markdown files.
