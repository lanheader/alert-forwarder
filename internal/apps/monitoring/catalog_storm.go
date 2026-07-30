package monitoring

func stormManifest() string {
	return `
apiVersion: v1
kind: ConfigMap
metadata:
  name: storm-config
  labels:
    app.kubernetes.io/name: storm
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: storm
data:
  storm.yaml: |
    storm.zookeeper.servers:
{{APP_PARAM:storm_zookeeper_servers_generated}}
    nimbus.seeds:
{{APP_PARAM:storm_nimbus_seeds_generated}}
    storm.local.dir: "/usr/local/storm/data"
    supervisor.slots.ports:
      - 6700
      - 6701
      - 6702
      - 6703
      - 6704
      - 6705
      - 6706
      - 6707
      - 6708
      - 6709
      - 6710
      - 6711
      - 6712
      - 6713
      - 6714
      - 6715
      - 6716
      - 6717
      - 6718
      - 6719
      - 6720
      - 6721
      - 6722
      - 6723
      - 6724
      - 6725
      - 6726
      - 6727
      - 6728
      - 6729
      - 6730
    topology.workers: 1
    nimbus.childopts: "-Xmx1024m"
    supervisor.childopts: "-Xmx1024m"
    worker.childopts: "-Xmx2048m"
    storm.log.dir: "/usr/local/storm/logs"
    drpc.servers:
      - "{{APP_PARAM:storm_drpc_servers_generated}}"
    storm.log4j2.conf.dir: "log4j2"
    supervisor.blobstore.class: "org.apache.storm.blobstore.NimbusBlobStore"
    supervisor.blobstore.download.thread.count: 5
    supervisor.blobstore.download.max_retries: 3
    supervisor.localizer.cache.target.size.mb: 10240
    supervisor.localizer.cleanup.interval.ms: 600000
    nimbus.blobstore.class: "org.apache.storm.blobstore.LocalFsBlobStore"
    nimbus.blobstore.expiration.secs: 600
    storm.blobstore.inputstream.buffer.size.bytes: 65536
    client.blobstore.class: "org.apache.storm.blobstore.NimbusBlobStore"
    storm.blobstore.replication.factor: 3
    storm.blobstore.acl.validation.enabled: false
    ui.host: 0.0.0.0
    ui.port: 8080
---
apiVersion: v1
kind: Service
metadata:
  name: storm-nimbus
  labels:
    app.kubernetes.io/name: storm-nimbus
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: storm
spec:
  selector:
    app.kubernetes.io/name: storm-nimbus
  ports:
    - name: nimbus
      port: 6627
      targetPort: 6627
---
apiVersion: v1
kind: Service
metadata:
  name: storm-nimbus-headless
  labels:
    app.kubernetes.io/name: storm-nimbus
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: storm
spec:
  clusterIP: None
  selector:
    app.kubernetes.io/name: storm-nimbus
  ports:
    - name: nimbus
      port: 6627
      targetPort: 6627
---
apiVersion: v1
kind: Service
metadata:
  name: storm-ui
  labels:
    app.kubernetes.io/name: storm-ui
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: storm
spec:
  type: "{{APP_PARAM:service_type}}"
  selector:
    app.kubernetes.io/name: storm-ui
  ports:
    - name: http
      port: 8080
      targetPort: 8080
---
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: storm-nimbus
  labels:
    app.kubernetes.io/name: storm-nimbus
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: storm
spec:
  serviceName: storm-nimbus-headless
  replicas: "{{APP_PARAM:nimbus_replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: storm-nimbus
  template:
    metadata:
      labels:
        app.kubernetes.io/name: storm-nimbus
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: storm
    spec:
      containers:
        - name: nimbus
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          command: ["storm", "nimbus", "-c", "storm.local.hostname=$(STORM_LOCAL_HOSTNAME).storm-nimbus-headless"]
          env:
            - name: STORM_LOCAL_HOSTNAME
              valueFrom:
                fieldRef:
                  apiVersion: v1
                  fieldPath: metadata.name
          ports:
            - name: nimbus
              containerPort: 6627
          volumeMounts:
            - name: config
              mountPath: /usr/local/storm/conf/storm.yaml
              subPath: storm.yaml
      volumes:
        - name: config
          configMap:
            name: storm-config
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: storm-supervisor
  labels:
    app.kubernetes.io/name: storm-supervisor
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: storm
spec:
  replicas: "{{APP_PARAM:supervisor_replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: storm-supervisor
  template:
    metadata:
      labels:
        app.kubernetes.io/name: storm-supervisor
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: storm
    spec:
      containers:
        - name: supervisor
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          command: ["storm", "supervisor"]
          volumeMounts:
            - name: config
              mountPath: /usr/local/storm/conf/storm.yaml
              subPath: storm.yaml
      volumes:
        - name: config
          configMap:
            name: storm-config
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: storm-ui
  labels:
    app.kubernetes.io/name: storm-ui
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: storm
spec:
  replicas: "{{APP_PARAM:ui_replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: storm-ui
  template:
    metadata:
      labels:
        app.kubernetes.io/name: storm-ui
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: storm
    spec:
      containers:
        - name: ui
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          command: ["storm", "ui"]
          ports:
            - name: http
              containerPort: 8080
          volumeMounts:
            - name: config
              mountPath: /usr/local/storm/conf/storm.yaml
              subPath: storm.yaml
      volumes:
        - name: config
          configMap:
            name: storm-config
`
}
