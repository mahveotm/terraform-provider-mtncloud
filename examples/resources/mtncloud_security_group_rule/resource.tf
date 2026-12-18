resource "mtncloud_security_group" "web" {
  name        = "web-servers"
  description = "SSH from one administrator address"
}

resource "mtncloud_security_group_rule" "ssh" {
  security_group_id      = mtncloud_security_group.web.id
  name                   = "allow-ssh"
  direction              = "ingress"
  policy                 = "accept"
  protocol               = "tcp"
  destination_port_range = "22"
  source_type            = "cidr"
  source                 = "203.0.113.10/32"
  destination_type       = "instance"
  ethertype              = "IPv4"
  enabled                = true
}
