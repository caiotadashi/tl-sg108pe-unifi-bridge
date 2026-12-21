const admin = db.getSiblingDB("admin");

admin.createUser({
  user: process.env.MONGO_USER,
  pwd: process.env.MONGO_PASS,
  roles: [
    "clusterMonitor",
    { db: "unifi", role: "dbOwner" },
    { db: "unifi_stat", role: "dbOwner" },
    { db: "unifi_audit", role: "dbOwner" },
    { db: "unifi_restore", role: "dbOwner" },
  ],
});
