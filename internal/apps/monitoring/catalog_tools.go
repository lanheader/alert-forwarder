package monitoring

import "strings"

func xxljobManifest() string {
	return `
apiVersion: v1
kind: Service
metadata:
  name: xxljob
  labels:
    app.kubernetes.io/name: xxljob
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: xxljob
spec:
  type: "{{APP_PARAM:service_type}}"
  selector:
    app.kubernetes.io/name: xxljob
  ports:
    - name: http
      port: 8080
      targetPort: 8080
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: xxljob
  labels:
    app.kubernetes.io/name: xxljob
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: xxljob
spec:
  replicas: "{{APP_PARAM:replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: xxljob
  template:
    metadata:
      labels:
        app.kubernetes.io/name: xxljob
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: xxljob
    spec:
      containers:
        - name: xxljob
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          env:
            - name: DB_HOST
              value: "{{APP_PARAM:db_host}}"
            - name: DB_NAME
              value: "{{APP_PARAM:db_name}}"
            - name: DB_USR
              value: "{{APP_PARAM:db_user}}"
            - name: DB_PSW
              value: "{{APP_PARAM:db_password}}"
            - name: DB_PORT
              value: "{{APP_PARAM:db_port}}"
          ports:
            - name: http
              containerPort: 8080
`
}

func vsftpdManifest() string {
	return `
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: vsftpd-data
  labels:
    app.kubernetes.io/name: vsftpd
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: vsftpd
spec:
  accessModes: ["ReadWriteOnce"]
  {{APP_PARAM:storage_class_block}}
  resources:
    requests:
      storage: "{{APP_PARAM:storage_size}}"
---
apiVersion: v1
kind: Service
metadata:
  name: vsftpd
  labels:
    app.kubernetes.io/name: vsftpd
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: vsftpd
spec:
  type: "{{APP_PARAM:service_type}}"
  selector:
    app.kubernetes.io/name: vsftpd
  ports:
    - name: ftp
      port: 21
      targetPort: 21
    - name: pasv-1
      port: 30051
      targetPort: 30051
    - name: pasv-2
      port: 30052
      targetPort: 30052
    - name: pasv-3
      port: 30053
      targetPort: 30053
    - name: pasv-4
      port: 30054
      targetPort: 30054
    - name: pasv-5
      port: 30055
      targetPort: 30055
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: vsftpd
  labels:
    app.kubernetes.io/name: vsftpd
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: vsftpd
spec:
  replicas: "{{APP_PARAM:replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: vsftpd
  template:
    metadata:
      labels:
        app.kubernetes.io/name: vsftpd
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: vsftpd
    spec:
      containers:
        - name: vsftpd
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          env:
            - name: FTP_USER
              value: "{{APP_PARAM:ftp_user}}"
            - name: FTP_PASS
              value: "{{APP_PARAM:ftp_password}}"
            - name: PASV_ADDRESS
              value: "{{APP_PARAM:pasv_address}}"
            - name: PASV_MIN_PORT
              value: "{{APP_PARAM:pasv_min_port}}"
            - name: PASV_MAX_PORT
              value: "{{APP_PARAM:pasv_max_port}}"
          volumeMounts:
            - name: data
              mountPath: /home/vsftpd
      volumes:
        - name: data
          persistentVolumeClaim:
            claimName: vsftpd-data
`
}

func nginxManifest() string {
	return `
apiVersion: v1
kind: ConfigMap
metadata:
  name: nginx-config
  labels:
    app.kubernetes.io/name: nginx
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: nginx
data:
  default.conf: |
    {{APP_PARAM:config_default_conf}}
---
apiVersion: v1
kind: Service
metadata:
  name: nginx
  labels:
    app.kubernetes.io/name: nginx
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: nginx
spec:
  type: "{{APP_PARAM:service_type}}"
  selector:
    app.kubernetes.io/name: nginx
  ports:
    - name: http
      port: 80
      targetPort: 80
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: nginx
  labels:
    app.kubernetes.io/name: nginx
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: nginx
spec:
  replicas: "{{APP_PARAM:replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: nginx
  template:
    metadata:
      labels:
        app.kubernetes.io/name: nginx
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: nginx
    spec:
      containers:
        - name: nginx
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          ports:
            - name: http
              containerPort: 80
          volumeMounts:
            - name: config
              mountPath: /etc/nginx/conf.d/default.conf
              subPath: default.conf
      volumes:
        - name: config
          configMap:
            name: nginx-config
`
}

func applyApplicationValueDefaults(application ApplicationSpec) ApplicationSpec {
	defaults := parameterDefaults(application.Parameters)
	if application.Values == nil {
		application.Values = map[string]string{}
	}
	for key, value := range defaults {
		if _, ok := application.Values[key]; !ok {
			application.Values[key] = value
		}
	}
	application.Values["storage_class_block"] = storageClassBlock(application.Values["storage_class"])
	return application
}

func defaultNginxConfigText() string {
	return `server {
  listen 80;
  server_name _;
  location / {
    root /usr/share/nginx/html;
    index index.html index.htm;
  }
}`
}

func storageClassBlock(storageClass string) string {
	storageClass = strings.TrimSpace(storageClass)
	if storageClass == "" {
		return ""
	}
	return "storageClassName: " + storageClass
}
