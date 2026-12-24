# An image with commands and a BASH_ENV file that vscode planted. See
# root-isolation.sh.
ARG IMAGE=scratch
FROM ${IMAGE}
USER root
COPY root-isolation-plant.sh /tmp/plant.sh
RUN /bin/sh /tmp/plant.sh
