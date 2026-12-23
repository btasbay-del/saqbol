#!/bin/bash
# NAT instance bootstrap (Amazon Linux 2023).
set -euxo pipefail
dnf install -y iptables-services
systemctl enable --now iptables

cat > /etc/sysctl.d/90-nat.conf <<'SYSCTL'
net.ipv4.ip_forward = 1
SYSCTL
sysctl --system

IFACE=$(ip route show default | awk '{print $5}' | head -n1)
# default AL2023 rules REJECT forwarded traffic; replace with NAT rules
iptables -F FORWARD
iptables -A FORWARD -s ${vpc_cidr} -j ACCEPT
iptables -A FORWARD -m state --state ESTABLISHED,RELATED -j ACCEPT
iptables -t nat -A POSTROUTING -o "$IFACE" -s ${vpc_cidr} -j MASQUERADE
service iptables save
