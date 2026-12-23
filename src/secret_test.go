package main

import (
	"strings"
	"testing"
)

// Shapes that an adversarial scan found in the store. The parts are joined
// here, so that a scanner of this repository does not take them for real.
func TestScanSecretShapes(t *testing.T) {
	const pass, long = "Xk9mP2vL7qRt", "3f9a8b7c6d5e4f3a2b1c0d9e8f7a6b5c"
	join := func(parts ...string) string { return strings.Join(parts, "") }
	for _, secret := range []string{
		"SECRET_KEY=django-insecure-" + long, "  secret_key_base: " + long, "secretKey: '" + long + "'", "  passphrase: correct-horse-91",
		"<username>deploy</username><password>" + pass + "</password>", "DEBUG smtp pass: " + pass + "  ", "  user: mailer\n  pass: " + pass, `{"user":"sa","pwd":"` + pass + `"}`,
		"+ curl -u admin:" + pass + " https://internal.example/api", "+ curl --user admin:" + pass + " https://x", "+ mysql -u root -p" + pass + " -h db app",
		"+ docker login -u ci -p " + pass + " registry.example", "+ sshpass -p " + pass + " ssh host", "+ redis-cli -h db -a " + pass + " ping",
		"DATABASE_URL=postgres://app:Xk9/mP2vL7qRt@db.internal:5432/app", "https://" + long + "@github.com/o/r.git",
		join("https://hooks.slack", ".com/services/T01ABCDEF/B01ABCDEF/abcdefghijklmnopqrstuvwx"), join("https://discord.com/api/", "webhooks/123456789012345678/", long),
		"https://acct.blob.core.windows.net/c/f.zip?sv=2022&sig=Zm9vYmFyYmF6cXV4cXV1eGNvcmdl%3D",
		join("ya", "29.a0AfH6SMBxfakefakefakefakefake"), join("S", "G.abcdefghijklmnopqrstuv.abcdefghijklmnopqrstuvwxyz0123456789"), join("whs", "ec_abcdefghijklmnopqrstuvwxyz012345"),
		join("BOT=123456789", ":AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsawx"), join("shp", "at_", long), join("AGE-SECRET", "-KEY-1", strings.ToUpper(long)),
		"\x1b[32mDB_PASSWORD\x1b[0m=" + pass, "{\x1b[34;1m\"password\"\x1b[0m\x1b[1;39m: \x1b[0;32m\"" + pass + "\"", "\x1b[01;31m\x1b[Kpassword\x1b[m\x1b[K=" + pass,
		"| username | password      |\n| admin    | " + pass + " |", "password\t" + pass, "CREATE USER app IDENTIFIED BY '" + pass + "';",
		"ENCRYPTION_KEY=" + long, "PRIVATE_KEY=MIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEA", "JWT_SIGNING_KEY=" + long, "> X-Auth: " + long, "_auth=YWRtaW46WGs5bVAydkw3cVJ0",
		"    client-key-data: LS0tLS1CRUdJTiBSU0EgUFJJVkFURSBLRVktLS0tLQo=", "  tls.key: LS0tLS1CRUdJTiBQUklWQVRFIEtFWS0tLS0tCk1JSUV2", "PuTTY-User-Key-File-3: ssh-ed25519",
		"Credential : admin/" + pass,
	} {
		if !hasSecret([]byte("line\n" + secret + "\nmore\n")) {
			t.Errorf("not recognized: %q", secret)
		}
	}
	for _, plain := range []string{
		"PASS: test-secrets.sh", "pass: 12", "  pass: true", "suite 3 pass: 12", "expected pass: ok", "Pass: all good", "pwd: /home/u/app", "docker run --name mysql -p 3306:3306 mysql:8", "docker run -u 1000:1000 app",
		"mysql -p", "mkdir -p mysql/data", "http://localhost:3000/a/b@2", "https://medium.com/@someone/a-very-long-title-of-a-post", "ssh://git@github.com/o/r", "git@github.com:o/r.git",
		"cache_key=user_list", "key: value", "primary_key: true", "foreign_key=orders.customer_id_v2_index", "monkey: 3f9a8b7c", "auth: enabled", "✓ auth-key is refused", "| password reset | done |",
		"passwords are hashed", "<label>password</label>", "SGML.parse.test", "npx jest -u", "test auth::key::parses ... ok", "sort -u names:list", "KEY  VALUE", "12:aa:bb:cc",
		"Credentials: 3 found", "author: Jo", "node --test -u a:b",
	} {
		if hasSecret([]byte("line\n" + plain + "\nmore\n")) {
			t.Errorf("wrongly treated as a secret: %q", plain)
		}
	}
}

// A password typed in a command must not get into the list of stored outputs.
func TestScanSecretsInLabels(t *testing.T) {
	for _, command := range []string{
		"curl -u admin:Xk9mP2vL7q https://x", "mysql -u root -pXk9mP2vL7q app", "mysql -p'Xk9mP2vL7q' app", "sshpass -p Xk9mP2vL7q ssh h", "redis-cli -a Xk9mP2vL7q ping",
		"docker login -u ci -p Xk9mP2vL7q reg", "curl.exe -s --user admin:Xk9mP2vL7q https://x", "curl -uadmin:Xk9mP2vL7q https://x", "psql postgres://app:Xk9/P2vL7q@db/app",
	} {
		if label := labelFor("s", "Bash", "/x", command); label.Command != "a command" {
			t.Errorf("stored: %s", label.Command)
		}
	}
	if label := labelFor("s", "Bash", "/x", "npm test -- cart"); label.Command != "npm test -- cart" {
		t.Error(label.Command)
	}
}
