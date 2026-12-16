# Container and Kubernetes example

`Dockerfile` builds the same read-only CLI for a single platform. The container runs as a non-root user and has no shell or Collector distribution. Build and smoke-test locally:

```sh
docker build -t otellens:dev .
docker run --rm otellens:dev --help
```

Routine CI runs Go checks only; it does not build or push a container image. Build and smoke-test the image locally with the commands above when needed. The project image registry is **GHCR** at `ghcr.io/mvaldes14/otel-lens`; source files stay in the Git repo and image layers live in the GitHub Container Registry package. `.github/workflows/publish-image.yml` can build and publish from `main` **only when manually dispatched**, after branding/IP and release review. It requires `packages: write` for its job and publishes a `sha-<full-commit>` tag; neither source pushes nor PRs publish images. No workflow has been dispatched or image published as part of this task. Prefer deploying by the resulting immutable image digest; verify GHCR package visibility and configure an `imagePullSecret` if cluster access is private. For offline transport use `docker save otellens:dev -o otellens.tar` and `docker load -i otellens.tar`.

`example-audit-job.yaml` shows how a Kubernetes Job can mount a Collector config and invoke `audit`. Replace the image reference with a published GHCR digest and supply `collector-audit-input` (or change the volume to an approved Secret). Avoid placing credentials in a ConfigMap; restrict access to the mounted config. The example needs no Kubernetes API token or cluster write privileges. Use an image built from a revision with `audit` support. Static findings do not fail the Job unless `--fail-on` is added; fatal input errors exit 2. No Job is applied by this repository.
