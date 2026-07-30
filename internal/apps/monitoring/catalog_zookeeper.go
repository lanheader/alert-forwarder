package monitoring

func zookeeperManifest() string {
	return `
apiVersion: v1
kind: Service
metadata:
  name: zookeeper
  labels:
    app.kubernetes.io/name: zookeeper
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: zookeeper
spec:
  type: "{{APP_PARAM:service_type}}"
  selector:
    app.kubernetes.io/name: zookeeper
  ports:
    - name: client
      port: 2181
      targetPort: 2181
    - name: server
      port: 2888
      targetPort: 2888
    - name: leader-election
      port: 3888
      targetPort: 3888
---
apiVersion: v1
kind: Service
metadata:
  name: zookeeper-headless
  labels:
    app.kubernetes.io/name: zookeeper
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: zookeeper
spec:
  clusterIP: None
  selector:
    app.kubernetes.io/name: zookeeper
  ports:
    - name: client
      port: 2181
      targetPort: 2181
    - name: server
      port: 2888
      targetPort: 2888
    - name: leader-election
      port: 3888
      targetPort: 3888
---
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: zookeeper
  labels:
    app.kubernetes.io/name: zookeeper
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: zookeeper
spec:
  serviceName: zookeeper-headless
  replicas: "{{APP_PARAM:replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: zookeeper
  template:
    metadata:
      labels:
        app.kubernetes.io/name: zookeeper
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: zookeeper
    spec:
      containers:
        - name: zookeeper
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          command:
            - sh
            - -ec
            - |
              export ZOO_DATA_DIR=/var/lib/zookeeper/data
              export ZOO_DATA_LOG_DIR=/var/lib/zookeeper/data/log
              export ZOO_LOG_DIR=/var/lib/zookeeper/logs
              mkdir -p "$ZOO_DATA_DIR" "$ZOO_DATA_LOG_DIR" "$ZOO_LOG_DIR"
              export ZOO_MY_ID="$((${HOSTNAME##*-} + 1))"
              export ZOO_SERVERS="{{APP_PARAM:zookeeper_servers_generated}}"
              exec /docker-entrypoint.sh zkServer.sh start-foreground
          env:
            - name: TZ
              value: Asia/Shanghai
            - name: ZK_SERVER_HEAP
              value: "{{APP_PARAM:heap_mb_generated}}"
            - name: ZOO_INIT_LIMIT
              value: "10"
            - name: ZOO_SYNC_LIMIT
              value: "5"
            - name: ZOO_TICK_TIME
              value: "2000"
            - name: ZOO_MAX_CLIENT_CNXNS
              value: "2048"
            - name: ZOO_AUTOPURGE_SNAPRETAINCOUNT
              value: "3"
            - name: ZOO_AUTOPURGE_PURGEINTERVAL
              value: "1"
            - name: ZOO_CFG_EXTRA
              value: "maxSessionTimeout=40000 minSessionTimeout=4000"
            - name: ZOO_4LW_COMMANDS_WHITELIST
              value: "ruok,mntr,conf,stat,srvr"
          livenessProbe:
            exec:
              command:
                - sh
                - -ec
                - echo ruok | nc -w 2 127.0.0.1 2181 | grep imok
            failureThreshold: 3
            initialDelaySeconds: 10
            periodSeconds: 10
            successThreshold: 1
            timeoutSeconds: 5
          readinessProbe:
            exec:
              command:
                - sh
                - -ec
                - echo ruok | nc -w 2 127.0.0.1 2181 | grep imok
            failureThreshold: 3
            initialDelaySeconds: 10
            periodSeconds: 10
            successThreshold: 1
            timeoutSeconds: 5
          resources:
            limits:
              cpu: "500m"
              memory: "384Mi"
            requests:
              cpu: "100m"
              memory: "384Mi"
          ports:
            - name: client
              containerPort: 2181
            - name: server
              containerPort: 2888
            - name: leader-election
              containerPort: 3888
          volumeMounts:
            - name: data
              mountPath: /var/lib/zookeeper
  volumeClaimTemplates:
    - metadata:
        name: data
      spec:
        accessModes: ["ReadWriteOnce"]
        {{APP_PARAM:storage_class_block}}
        resources:
          requests:
            storage: "{{APP_PARAM:storage_size}}"
`
}

func zkuiManifest() string {
	return `
apiVersion: v1
kind: Service
metadata:
  name: zkui
  labels:
    app.kubernetes.io/name: zkui
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: zkui
spec:
  type: "{{APP_PARAM:service_type}}"
  selector:
    app.kubernetes.io/name: zkui
  ports:
    - name: http
      port: 9090
      targetPort: 9090
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: zkui
  labels:
    app.kubernetes.io/name: zkui
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: zkui
spec:
  replicas: 1
  selector:
    matchLabels:
      app.kubernetes.io/name: zkui
  template:
    metadata:
      labels:
        app.kubernetes.io/name: zkui
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: zkui
    spec:
      containers:
        - name: zkui
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          env:
            - name: ZK_SERVER
              value: "{{APP_PARAM:zookeeper_address}}"
            - name: ZKUI_ADMIN_PSW
              value: "{{APP_PARAM:admin_password}}"
            - name: ZKUI_APPCONFIG_PSW
              value: "{{APP_PARAM:config_password}}"
          ports:
            - name: http
              containerPort: 9090
`
}
