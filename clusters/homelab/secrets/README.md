# Sealed secrets

`SealedSecret` manifests only, created with `bootstrap/seal-secrets.sh`.
Anything here is safe to commit: it can only be decrypted by this cluster's
sealed-secrets key, which is backed up offline (docs/runbooks/bootstrap.md).
Plain `Secret` manifests are rejected by `make policy`.
