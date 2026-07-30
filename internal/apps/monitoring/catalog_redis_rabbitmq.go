package monitoring

func redisManifest() string {
	return `
apiVersion: v1
kind: Service
metadata:
  name: redis
  labels:
    app.kubernetes.io/name: redis
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: redis
spec:
  type: "{{APP_PARAM:service_type}}"
  selector:
    app.kubernetes.io/name: redis
  ports:
    - name: redis
      port: 6379
      targetPort: 6379
---
apiVersion: v1
kind: Service
metadata:
  name: redis-headless
  labels:
    app.kubernetes.io/name: redis
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: redis
spec:
  clusterIP: None
  selector:
    app.kubernetes.io/name: redis
  ports:
    - name: redis
      port: 6379
      targetPort: 6379
---
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: redis
  labels:
    app.kubernetes.io/name: redis
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: redis
spec:
  serviceName: redis-headless
  replicas: "{{APP_PARAM:replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: redis
  template:
    metadata:
      labels:
        app.kubernetes.io/name: redis
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: redis
    spec:
      containers:
        - name: redis
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          command: ["sh", "-c"]
          args:
            - "redis-server --appendonly yes --protected-mode no --requirepass {{APP_PARAM:password}}"
          ports:
            - name: redis
              containerPort: 6379
          volumeMounts:
            - name: data
              mountPath: /data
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

func rabbitmqManifest() string {
	return `
apiVersion: v1
kind: Service
metadata:
  name: rabbitmq
  labels:
    app.kubernetes.io/name: rabbitmq
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: rabbitmq
spec:
  type: "{{APP_PARAM:service_type}}"
  selector:
    app.kubernetes.io/name: rabbitmq
  ports:
    - name: amqp
      port: 5672
      targetPort: 5672
    - name: http
      port: 15672
      targetPort: 15672
    - name: metrics
      port: 15692
      targetPort: 15692
    - name: cluster
      port: 25672
      targetPort: 25672
    - name: epmd
      port: 4369
      targetPort: 4369
---
apiVersion: v1
kind: Service
metadata:
  name: rabbitmq-headless
  labels:
    app.kubernetes.io/name: rabbitmq
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: rabbitmq
spec:
  clusterIP: None
  selector:
    app.kubernetes.io/name: rabbitmq
  ports:
    - name: amqp
      port: 5672
      targetPort: 5672
    - name: http
      port: 15672
      targetPort: 15672
    - name: metrics
      port: 15692
      targetPort: 15692
    - name: cluster
      port: 25672
      targetPort: 25672
    - name: epmd
      port: 4369
      targetPort: 4369
---
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: rabbitmq
  labels:
    app.kubernetes.io/name: rabbitmq
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: rabbitmq
spec:
  serviceName: rabbitmq-headless
  replicas: "{{APP_PARAM:replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: rabbitmq
  template:
    metadata:
      labels:
        app.kubernetes.io/name: rabbitmq
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: rabbitmq
    spec:
      containers:
        - name: rabbitmq
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          env:
            - name: RABBITMQ_DEFAULT_USER
              value: "{{APP_PARAM:username}}"
            - name: RABBITMQ_DEFAULT_PASS
              value: "{{APP_PARAM:password}}"
          ports:
            - name: amqp
              containerPort: 5672
            - name: http
              containerPort: 15672
            - name: metrics
              containerPort: 15692
            - name: cluster
              containerPort: 25672
            - name: epmd
              containerPort: 4369
          volumeMounts:
            - name: data
              mountPath: /var/lib/rabbitmq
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
