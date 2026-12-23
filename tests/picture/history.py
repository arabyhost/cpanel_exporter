"""A week of figures for three accounts, to look at the dashboard with: history.py > history.txt"""
import math
import time

GB, DAY, STEP = 1024 ** 3, 86400, 600
now = int(time.time()) // STEP * STEP
accounts = {  # disk now, growth a day, limit; files, limit; bandwidth a day, limit
    "shop": (17.6 * GB, 0.55 * GB, 20 * GB, 212000, 400000, 4.1 * GB, 200 * GB),
    "blog": (3.1 * GB, 0.02 * GB, 10 * GB, 61000, 250000, 0.6 * GB, 100 * GB),
    "clinic": (6.4 * GB, 0.05 * GB, 10 * GB, 231000, 250000, 1.2 * GB, 100 * GB),
}
mailboxes = {("shop", "orders@shop.example"): 0.93, ("shop", "info@shop.example"): 0.41, ("clinic", "desk@clinic.example"): 0.68, ("blog", "me@blog.example"): 0.12}
certificates = {("shop", "shop.example"): 61, ("shop", "www.shop.example"): 61, ("blog", "blog.example"): 34, ("clinic", "clinic.example"): 7}
rows = {}


def add(name, labels, at, value):
    text = ",".join('%s="%s"' % pair for pair in labels.items())
    rows.setdefault(name, []).append((text, at, value))


for back in range(7 * DAY, -1, -STEP):
    at = now - back
    wave = math.sin(at / DAY * 2 * math.pi)
    for account, (disk, growth, disk_limit, files, files_limit, traffic, traffic_limit) in accounts.items():
        label = {"account": account}
        add("cpanel_up", label, at, 1)
        add("cpanel_disk_used_bytes", label, at, disk - growth * back / DAY + 0.04 * GB * wave)
        add("cpanel_disk_limit_bytes", label, at, disk_limit)
        add("cpanel_files_used", label, at, int(files - files * 0.004 * back / DAY + files * 0.002 * wave))
        add("cpanel_files_limit", label, at, files_limit)
        add("cpanel_bandwidth_used_bytes", label, at, traffic * (22 - back / DAY))
        add("cpanel_bandwidth_limit_bytes", label, at, traffic_limit)
    for (account, mailbox), share in mailboxes.items():
        add("cpanel_mailbox_used_bytes", {"account": account, "mailbox": mailbox}, at, share * GB)
        add("cpanel_mailbox_limit_bytes", {"account": account, "mailbox": mailbox}, at, GB)
    for (account, domain), days in certificates.items():
        add("cpanel_certificate_not_after_timestamp_seconds", {"account": account, "domain": domain}, at, now + days * DAY)
        add("cpanel_certificate_self_signed", {"account": account, "domain": domain}, at, 0)

for name, values in rows.items():
    print("# TYPE", name, "gauge")
    for text, at, value in sorted(values):
        print("%s{%s} %s %d" % (name, text, value, at))
print("# EOF")
