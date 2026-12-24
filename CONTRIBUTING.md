# Contributing

Read the architecture, security notes and development guide first. Work in a feature branch, keep generated data out of version control and avoid unrelated edits. Preserve the original asset ZIP, source coordinates and four-background preview. Keep brand attribution intact. Do not add a license without owner authorization.

Use gofmt and explicit Git argument arrays. Use parameterized SQL, authorization on each endpoint and transactional migrations for schema changes. Never add a web action or JSON endpoint that writes files, Git objects, refs or merges. Use local CLI operations in disposable repositories. Use translated interface strings, focus-visible controls, responsive layouts and motion preferences.

Run make setup, make build, make lint, make test and make test-helper. Run the browser checks from the repository root with Python Playwright and Chromium installed using `python3 frontend/visual.py`. Review the generated screenshots for secrets, overflow and clarity before committing any updated evidence. Describe the tests performed, limitations, migration and rollback requirements in the pull request. Report security issues privately.
