package monitoring

func nacosManifest() string {
	return `
apiVersion: v1
kind: Service
metadata:
  name: nacos
  labels:
    app.kubernetes.io/name: nacos
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: nacos
spec:
  type: "{{APP_PARAM:service_type}}"
  selector:
    app.kubernetes.io/name: nacos
  ports:
    - name: http
      port: 8848
      targetPort: 8848
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: nacos-cm
  annotations:
    originName: nacos-cm
  labels:
    app.kubernetes.io/name: nacos
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: nacos
data:
  mysql.db.host: "{{APP_PARAM:db_host}}"
  mysql.db.name: "{{APP_PARAM:db_name}}"
  mysql.param: "{{APP_PARAM:db_param}}"
  mysql.password: "{{APP_PARAM:db_password}}"
  mysql.port: "{{APP_PARAM:db_port}}"
  mysql.user: "{{APP_PARAM:db_user}}"
  nacos.auth.enable: "{{APP_PARAM:auth_enable}}"
  nacos.auth.identity.key: "{{APP_PARAM:auth_identity_key}}"
  nacos.auth.identity.value: "{{APP_PARAM:auth_identity_value}}"
  nacos.auth.token: "{{APP_PARAM:auth_token}}"
---
apiVersion: v1
kind: Service
metadata:
  name: nacos-headless
  labels:
    app.kubernetes.io/name: nacos
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: nacos
spec:
  clusterIP: None
  selector:
    app.kubernetes.io/name: nacos
  ports:
    - name: http
      port: 8848
      targetPort: 8848
---
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: nacos
  labels:
    app.kubernetes.io/name: nacos
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: nacos
spec:
  serviceName: nacos-headless
  replicas: "{{APP_PARAM:replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: nacos
  template:
    metadata:
      labels:
        app.kubernetes.io/name: nacos
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: nacos
    spec:
      containers:
        - name: nacos
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          env:
            - name: MYSQL_SERVICE_HOST
              valueFrom:
                configMapKeyRef:
                  name: nacos-cm
                  key: mysql.db.host
            - name: MYSQL_SERVICE_DB_NAME
              valueFrom:
                configMapKeyRef:
                  name: nacos-cm
                  key: mysql.db.name
            - name: MYSQL_SERVICE_PORT
              valueFrom:
                configMapKeyRef:
                  name: nacos-cm
                  key: mysql.port
            - name: MYSQL_SERVICE_USER
              valueFrom:
                configMapKeyRef:
                  name: nacos-cm
                  key: mysql.user
            - name: MYSQL_SERVICE_PASSWORD
              valueFrom:
                configMapKeyRef:
                  name: nacos-cm
                  key: mysql.password
            - name: MYSQL_SERVICE_DB_PARAM
              valueFrom:
                configMapKeyRef:
                  name: nacos-cm
                  key: mysql.param
            - name: NACOS_AUTH_ENABLE
              valueFrom:
                configMapKeyRef:
                  name: nacos-cm
                  key: nacos.auth.enable
            - name: NACOS_AUTH_IDENTITY_KEY
              valueFrom:
                configMapKeyRef:
                  name: nacos-cm
                  key: nacos.auth.identity.key
            - name: NACOS_AUTH_IDENTITY_VALUE
              valueFrom:
                configMapKeyRef:
                  name: nacos-cm
                  key: nacos.auth.identity.value
            - name: NACOS_AUTH_TOKEN
              valueFrom:
                configMapKeyRef:
                  name: nacos-cm
                  key: nacos.auth.token
            - name: SPRING_DATASOURCE_PLATFORM
              value: mysql
            - name: MODE
              value: "{{APP_PARAM:mode}}"
            - name: NACOS_SERVER_PORT
              value: "8848"
            - name: PREFER_HOST_MODE
              value: hostname
            - name: NACOS_SERVERS
              value: "{{APP_PARAM:nacos_servers_generated}}"
          ports:
            - name: http
              containerPort: 8848
            - name: client-rpc
              containerPort: 9848
            - name: raft-rpc
              containerPort: 9849
            - name: old-raft-rpc
              containerPort: 7848
          readinessProbe:
            httpGet:
              path: /nacos/actuator/health
              port: http
            initialDelaySeconds: 20
            periodSeconds: 10
          livenessProbe:
            httpGet:
              path: /nacos/actuator/health
              port: http
            initialDelaySeconds: 60
            periodSeconds: 20
`
}

func apolloManifest() string {
	return `
apiVersion: v1
kind: Service
metadata:
  name: apollo
  labels:
    app.kubernetes.io/name: apollo
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: apollo
spec:
  type: "{{APP_PARAM:service_type}}"
  selector:
    app.kubernetes.io/name: apollo
  ports:
    - name: portal
      port: 8070
      targetPort: 8070
    - name: config
      port: 8080
      targetPort: 8080
    - name: admin
      port: 8090
      targetPort: 8090
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: apollo
  labels:
    app.kubernetes.io/name: apollo
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: apollo
spec:
  replicas: "{{APP_PARAM:replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: apollo
  template:
    metadata:
      labels:
        app.kubernetes.io/name: apollo
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: apollo
    spec:
      containers:
        - name: apollo-configservice
          image: "{{APP_PARAM:config_image}}"
          imagePullPolicy: IfNotPresent
          env:
            - name: DS_URL
              value: "jdbc:mysql://{{APP_PARAM:db_host}}:{{APP_PARAM:db_port}}/{{APP_PARAM:config_db_name}}?{{APP_PARAM:jdbc_options}}"
            - name: DS_USERNAME
              value: "{{APP_PARAM:db_user}}"
            - name: DS_PASSWORD
              value: "{{APP_PARAM:db_password}}"
            - name: JAVA_OPTS
              value: "{{APP_PARAM:service_java_opts}}"
          ports:
            - name: config
              containerPort: 8080
        - name: apollo-adminservice
          image: "{{APP_PARAM:admin_image}}"
          imagePullPolicy: IfNotPresent
          env:
            - name: DS_URL
              value: "jdbc:mysql://{{APP_PARAM:db_host}}:{{APP_PARAM:db_port}}/{{APP_PARAM:config_db_name}}?{{APP_PARAM:jdbc_options}}"
            - name: DS_USERNAME
              value: "{{APP_PARAM:db_user}}"
            - name: DS_PASSWORD
              value: "{{APP_PARAM:db_password}}"
            - name: JAVA_OPTS
              value: "{{APP_PARAM:service_java_opts}}"
          ports:
            - name: admin
              containerPort: 8090
        - name: apollo-portal
          image: "{{APP_PARAM:portal_image}}"
          imagePullPolicy: IfNotPresent
          env:
            - name: APOLLO_PORTAL_ENVS
              value: "{{APP_PARAM:portal_envs}}"
            - name: DS_URL
              value: "jdbc:mysql://{{APP_PARAM:db_host}}:{{APP_PARAM:db_port}}/{{APP_PARAM:portal_db_name}}?{{APP_PARAM:jdbc_options}}"
            - name: DS_USERNAME
              value: "{{APP_PARAM:db_user}}"
            - name: DS_PASSWORD
              value: "{{APP_PARAM:db_password}}"
            - name: DEV_META
              value: "{{APP_PARAM:dev_meta}}"
            - name: JAVA_OPTS
              value: "{{APP_PARAM:portal_java_opts}}"
          ports:
            - name: portal
              containerPort: 8070
`
}
