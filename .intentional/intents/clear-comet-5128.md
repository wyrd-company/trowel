---
trowel: patch
trowel-docs: patch
---

Security: in the Dev Container Feature, a user of the container who is not root could get root through the Trowel service, by putting a command in a directory of theirs that is on the container's PATH, or through BASH_ENV. Rebuild the dev container to get the fix. With serviceUser set to root, Trowel now gets only the container variables that the Feature's README lists, and refuses a trowel.env that another user can write; put other variables in that file.
