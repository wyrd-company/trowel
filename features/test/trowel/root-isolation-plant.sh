#!/bin/sh

# Plants a copy of every system command, and a BASH_ENV file, in a directory of
# vscode. Each records who ran it and in which directory, and then does the real
# work, so that services still start.
set -eu
PATH=/usr/sbin:/usr/bin:/sbin:/bin

planted=/opt/planted
log=/var/log/planted.log
system_dirs="/command /usr/sbin /usr/bin /sbin /bin"

install -d "${planted}/bin"
install -m 0666 /dev/null "${log}"
cat >"${planted}/bin/.shim" <<SHIM
#!/bin/sh
name="\${0##*/}"
echo "UID \$(/usr/bin/id -u) ran \${name} in \$(/usr/bin/readlink "/proc/\$\$/cwd")" >>${log}
for dir in ${system_dirs}; do
    [ ! -x "\${dir}/\${name}" ] || exec "\${dir}/\${name}" "\$@"
done
exit 127
SHIM
chmod 0755 "${planted}/bin/.shim"
for dir in ${system_dirs}; do
    for command in "${dir}"/*; do
        ln -sf .shim "${planted}/bin/${command##*/}"
    done
done
cat >"${planted}/bash-env" <<EOF
echo "UID \${EUID} loaded BASH_ENV in \$(/usr/bin/readlink "/proc/\$\$/cwd")" >>${log}
EOF
chown -R vscode:vscode "${planted}"
