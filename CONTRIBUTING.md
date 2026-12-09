# Contributing

Contributions to **OpenPod** are welcome. Please keep the following guidelines in mind before opening a pull request:

1. **Developer Certificate of Origin (DCO):** Every commit must include a `Signed-off-by:` trailer certifying that you have the right to submit the contribution under the MIT license (`git commit -s`). See [developercertificate.org](https://developercertificate.org/).
2. **Zero external Go dependencies:** Keep the bundled Go engine buildable with the Go standard library only (`CGO_ENABLED=0`) and embedded web assets.
3. **Never commit private data, secrets, or build artifacts:** Keep TLS certificates/keys, MQTT credentials, calendar URLs, device serials, factory MAC addresses, personal LAN IPs, `.apk` files, `.so` binaries, and keystores out of git.
4. **Verify builds before submitting:** Run `go vet ./...` and test `./android/build-apk.sh` when Android SDK tools are available.
5. **Line endings & formatting:** Use LF (`\n`) for Go, Java, XML, shell, web, YAML, and Markdown files, and keep docs free of em dashes.
