# Integration tests

These tests exercise the Meshery client against a real Meshery server.
They are behind the `integration` build tag, so `go test ./...` and CI
never run them.

## Run

1. Start a local Meshery (or point at one you already run):

   ```bash
   docker compose -f tests/integration/docker-compose.test.yaml up -d --wait
   ```

2. Get an API token from Meshery (Settings -> API tokens) and run:

   ```bash
   MESHERY_API_TOKEN=<token> make integration-test
   # MESHERY_SERVER_URL defaults to http://localhost:9081
   ```

3. Tear down:

   ```bash
   docker compose -f tests/integration/docker-compose.test.yaml down
   ```

Without `MESHERY_API_TOKEN` the tests skip, so the target is safe to run
anywhere.
