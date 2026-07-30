<template>
  <div class="page-stack">
    <div class="dashboard-grid dashboard-grid--cards">
      <el-card class="summary-card">
        <span>运行状态</span>
        <strong>{{ statusText }}</strong>
      </el-card>
      <el-card class="summary-card summary-card--info">
        <span>配置版本</span>
        <strong>{{ state.active_revision?.version ? `v${state.active_revision.version}` : '默认配置' }}</strong>
      </el-card>
      <el-card class="summary-card summary-card--success">
        <span>已启用应用</span>
        <strong>{{ enabledResourceCount }}</strong>
      </el-card>
      <el-card class="summary-card">
        <span>部署命名空间</span>
        <strong class="summary-card__compact">{{ currentNamespace }}</strong>
      </el-card>
    </div>

    <el-card v-if="form" class="marketplace-command-card" shadow="never">
      <div class="marketplace-command-card__content">
        <div class="marketplace-command-card__status">
          <span>集群环境</span>
          <strong>{{ clusterCheckState.text }}</strong>
          <el-tag size="small" :type="clusterCheckState.type">{{ currentNamespace }}</el-tag>
        </div>
        <div class="marketplace-command-card__actions">
          <el-button :loading="checking" :disabled="busy" @click="preflight">检查集群环境</el-button>
          <el-button type="primary" :loading="bulkInstalling" :disabled="busy && !bulkInstalling" @click="openInstallAllMonitoringDialog">
            安装/更新监控套件
          </el-button>
          <el-button :loading="importingDirectory" :disabled="busy && !importingDirectory" @click="triggerDirectoryUpload">导入项目目录</el-button>
          <el-button plain :disabled="busy" @click="openCustomEditor()">新增自定义应用</el-button>
        </div>
      </div>
    </el-card>

    <SectionCard v-if="preflightResult" title="集群环境检查">
      <el-descriptions :column="3" border>
        <el-descriptions-item label="连接状态">{{ preflightResult.connected ? '连接成功' : '连接失败' }}</el-descriptions-item>
        <el-descriptions-item label="Kubernetes 版本">{{ preflightResult.version || '-' }}</el-descriptions-item>
        <el-descriptions-item label="节点架构">{{ (preflightResult.architectures || []).join('、') || '-' }}</el-descriptions-item>
      </el-descriptions>
      <div class="marketplace-preflight-table">
        <el-table :data="preflightResult.permissions || []" border class="section-gap">
          <el-table-column prop="verb" label="操作" width="120" />
          <el-table-column prop="resource" label="资源" />
          <el-table-column label="范围" min-width="240">
            <template #default="{ row }">{{ row.namespace || '集群' }}{{ row.resource_name ? ` / ${row.resource_name}` : '' }}</template>
          </el-table-column>
          <el-table-column label="结果" width="120">
            <template #default="{ row }">
              <el-tag :type="row.allowed ? 'success' : 'danger'">{{ row.allowed ? '允许' : '缺少权限' }}</el-tag>
            </template>
          </el-table-column>
        </el-table>
      </div>
      <el-alert
        v-for="warning in preflightResult.warnings || []"
        :key="warning"
        :title="warning"
        type="warning"
        show-icon
        :closable="false"
        class="section-gap"
      />
    </SectionCard>

    <el-tabs v-model="pageTab" class="marketplace-page-tabs">
      <el-tab-pane label="监控套件" name="monitoring">
        <section class="marketplace-section">
          <div class="marketplace-section__header">
            <div>
              <h2>监控组件目录</h2>
              <p>保留原有监控栈安装方式，适合先把监控链路打通，再按项目逐步扩展标准中间件。</p>
            </div>
          </div>

          <div v-if="loading || !form" class="console-loading">
            <el-skeleton :rows="12" animated />
          </div>

          <div v-else class="marketplace-groups">
            <section v-for="group in monitoringGroups" :key="group.key" class="marketplace-group">
              <div class="marketplace-group__header">
                <div>
                  <h3>{{ group.label }}</h3>
                  <p>{{ group.description }}</p>
                </div>
                <el-button
                  size="small"
                  :loading="operatingGroupKey === group.key"
                  :disabled="busy && operatingGroupKey !== group.key"
                  @click="installMonitoringGroup(group)"
                >
                  安装/更新本组
                </el-button>
              </div>

              <div class="marketplace-grid">
                <el-card v-for="item in group.items" :key="item.key" class="marketplace-app-card" shadow="never">
                  <div class="marketplace-app-card__header">
                    <div class="marketplace-app-card__identity">
                      <span>{{ item.category }}</span>
                      <h3>{{ item.label }}</h3>
                    </div>
                    <el-tag size="small" :type="monitoringState(item).type">{{ monitoringState(item).text }}</el-tag>
                  </div>

                  <p class="marketplace-app-card__description">{{ item.description }}</p>

                  <dl class="marketplace-app-card__meta">
                    <div>
                      <dt>镜像版本</dt>
                      <dd :title="form.stack.images[item.key]">{{ form.stack.images[item.key] || '-' }}</dd>
                    </div>
                    <div>
                      <dt>安装清单</dt>
                      <dd>{{ isMonitoringManifestCustomized(item) ? '自定义 YAML' : '自动生成' }}</dd>
                    </div>
                    <div>
                      <dt>依赖应用</dt>
                      <dd>{{ dependencyText(item.dependencies) }}</dd>
                    </div>
                  </dl>

                  <div class="marketplace-app-card__actions">
                    <el-button size="small" :disabled="busy" @click="openMonitoringConfig(item)">配置</el-button>
                    <el-button size="small" :loading="manifestLoading && activeManifestApp?.key === item.key" :disabled="busy" @click="openMonitoringManifest(item)">编辑清单</el-button>
                    <el-button
                      size="small"
                      type="primary"
                      :loading="operatingKey === item.key"
                      :disabled="busy && operatingKey !== item.key"
                      @click="installMonitoringItem(item)"
                    >
                      安装/更新
                    </el-button>
                    <el-button
                      size="small"
                      type="danger"
                      plain
                      :disabled="busy && operatingKey !== item.key"
                      @click="openUninstallDialog(item, false)"
                    >
                      卸载
                    </el-button>
                  </div>
                </el-card>
              </div>
            </section>
          </div>
        </section>
      </el-tab-pane>

      <el-tab-pane label="标准中间件" name="standard">
        <section class="marketplace-section">
          <div class="marketplace-section__header">
            <div>
              <h2>标准应用目录</h2>
              <p>面向不同项目重复部署的标准中间件。优先通过参数定义统一镜像、账号、存储、地址等常改项，复杂差异再落回 YAML 模板。</p>
            </div>
          </div>

          <div v-if="loading || !form" class="console-loading">
            <el-skeleton :rows="12" animated />
          </div>

          <div v-else class="marketplace-groups">
            <section v-for="group in standardGroups" :key="group.key" class="marketplace-group">
              <div class="marketplace-group__header">
                <div>
                  <h3>{{ group.label }}</h3>
                  <p>{{ group.description }}</p>
                </div>
              </div>

              <div class="marketplace-grid">
                <el-card v-for="item in group.items" :key="item.key" class="marketplace-app-card" shadow="never">
                  <div class="marketplace-app-card__header">
                    <div class="marketplace-app-card__identity">
                      <span>{{ item.category }}</span>
                      <h3>{{ item.name }}</h3>
                    </div>
                    <el-tag size="small" :type="applicationState(item).type">{{ applicationState(item).text }}</el-tag>
                  </div>

                  <p class="marketplace-app-card__description">{{ item.description }}</p>

                  <dl class="marketplace-app-card__meta">
                    <div>
                      <dt>目录来源</dt>
                      <dd>{{ hasSavedApplication(item.key) ? '已保存覆盖' : '标准模板' }}</dd>
                    </div>
                    <div>
                      <dt>安装清单</dt>
                      <dd>{{ isApplicationManifestCustomized(item) ? '自定义 YAML' : '自动生成' }}</dd>
                    </div>
                    <div>
                      <dt>参数数量</dt>
                      <dd>{{ item.parameters?.length || 0 }} 个</dd>
                    </div>
                    <div>
                      <dt>依赖应用</dt>
                      <dd>{{ dependencyText(item.dependencies) }}</dd>
                    </div>
                  </dl>

                  <div class="marketplace-app-card__actions">
                    <el-button size="small" :disabled="busy" @click="openStandardEditor(item.key)">配置</el-button>
                    <el-button
                      size="small"
                      :loading="manifestLoading && activeManifestApp?.key === item.key"
                      :disabled="busy"
                      @click="openStandardManifest(item)"
                    >
                      编辑清单
                    </el-button>
                    <el-button
                      size="small"
                      type="primary"
                      :loading="operatingKey === item.key"
                      :disabled="busy && operatingKey !== item.key"
                      @click="openInstallDialog(item)"
                    >
                      {{ item.built_in ? '安装/更新' : (item.enabled ? '更新' : '安装') }}
                    </el-button>
                    <el-button
                      size="small"
                      type="danger"
                      plain
                      :disabled="busy && operatingKey !== item.key"
                      @click="openUninstallDialog(item, true)"
                    >
                      卸载
                    </el-button>
                  </div>
                </el-card>
              </div>
            </section>
          </div>
        </section>
      </el-tab-pane>

      <el-tab-pane label="自定义应用" name="custom">
        <section class="marketplace-section">
          <div class="marketplace-section__header">
            <div>
              <h2>自定义应用</h2>
              <p>支持直接粘贴或上传项目 YAML，再自动识别镜像、数据库、账号密码、存储容量等常改项，生成项目级配置面板。</p>
            </div>
            <div class="application-editor__actions">
              <el-button :loading="importingDirectory" :disabled="busy && !importingDirectory" @click="triggerDirectoryUpload">导入项目目录</el-button>
              <el-button type="primary" :disabled="busy" @click="openCustomEditor()">新增应用</el-button>
            </div>
          </div>

          <div v-if="loading || !form" class="console-loading">
            <el-skeleton :rows="10" animated />
          </div>

          <SectionCard v-else-if="!customApplications.length" title="尚无自定义应用" description="从项目目录复制一份 YAML，或者直接上传现有部署清单，就可以把它纳入标准化目录。">
            <div class="application-empty">
              <el-button type="primary" @click="openCustomEditor()">新增第一条自定义应用</el-button>
            </div>
          </SectionCard>

          <div v-else class="marketplace-grid marketplace-grid--custom">
            <el-card v-for="item in customApplications" :key="item.key" class="marketplace-app-card" shadow="never">
              <div class="marketplace-app-card__header">
                <div class="marketplace-app-card__identity">
                  <span>{{ item.category || '自定义分类' }}</span>
                  <h3>{{ item.name }}</h3>
                </div>
                <el-tag size="small" :type="applicationState(item).type">{{ applicationState(item).text }}</el-tag>
              </div>

              <p class="marketplace-app-card__description">{{ item.description || '未填写说明，建议补充部署用途、上下游依赖和使用范围。' }}</p>

              <dl class="marketplace-app-card__meta">
                <div>
                  <dt>应用标识</dt>
                  <dd>{{ item.key }}</dd>
                </div>
                <div>
                  <dt>参数数量</dt>
                  <dd>{{ item.parameters?.length || 0 }} 个</dd>
                </div>
                <div>
                  <dt>依赖应用</dt>
                  <dd>{{ dependencyText(item.dependencies) }}</dd>
                </div>
              </dl>

              <div class="marketplace-app-card__actions">
                <el-button size="small" :disabled="busy" @click="openCustomEditor(item.key)">编辑</el-button>
                <el-button
                  size="small"
                  type="primary"
                  :loading="operatingKey === item.key"
                  :disabled="busy && operatingKey !== item.key"
                  @click="openInstallDialog(item)"
                >
                  安装/更新
                </el-button>
                <el-button
                  size="small"
                  type="danger"
                  plain
                  :disabled="busy && operatingKey !== item.key"
                  @click="openUninstallDialog(item, true)"
                >
                  卸载
                </el-button>
                <el-button size="small" text type="danger" :disabled="busy" @click="deleteCustomApplication(item)">删除</el-button>
              </div>
            </el-card>
          </div>
        </section>
      </el-tab-pane>

      <el-tab-pane label="公共配置" name="common">
        <SectionCard title="公共配置" description="这里维护标准中间件和自定义应用共享的多套环境参数。安装时只需要选择环境，命名空间和数据库等参数会自动带出。">
          <el-form v-if="form && commonConfig.environments.length" label-position="top">
            <div class="inline-form__actions">
              <el-form-item label="当前环境" class="common-config-toolbar__field">
                <el-select v-model="commonConfig.selectedEnvironment" placeholder="请选择环境" @change="handleCommonEnvironmentChange">
                  <el-option
                    v-for="item in commonEnvironmentOptions"
                    :key="item.key"
                    :label="item.label"
                    :value="item.key"
                  />
                </el-select>
              </el-form-item>
              <el-button plain @click="addCommonEnvironment">新增环境</el-button>
              <el-button
                type="danger"
                plain
                :disabled="commonConfig.environments.length <= 1"
                @click="removeCommonEnvironment"
              >
                删除当前环境
              </el-button>
            </div>
            <div class="form-grid monitoring-form-grid monitoring-form-grid--three">
              <el-form-item label="环境名称">
                <el-input v-model="commonConfig.environmentName" placeholder="例如 生产环境、测试环境" />
              </el-form-item>
              <el-form-item label="部署命名空间">
                <el-select v-model="commonConfig.namespace" filterable allow-create placeholder="选择或输入默认命名空间">
                  <el-option v-for="item in namespaceOptions" :key="item" :label="item" :value="item" />
                </el-select>
              </el-form-item>
              <el-form-item label="默认 Service 类型">
                <el-select v-model="commonConfig.serviceType">
                  <el-option label="ClusterIP" value="ClusterIP" />
                  <el-option label="NodePort" value="NodePort" />
                  <el-option label="LoadBalancer" value="LoadBalancer" />
                </el-select>
              </el-form-item>
              <el-form-item label="默认 StorageClass">
                <el-select v-model="commonConfig.storageClass" filterable clearable allow-create placeholder="使用集群默认 StorageClass">
                  <el-option v-for="item in storageClasses" :key="item" :label="item" :value="item" />
                </el-select>
              </el-form-item>
              <el-form-item label="镜像仓库前缀">
                <el-input v-model="commonConfig.imageRegistry" placeholder="例如 docker.e6gpshk.com:8443/e6yun-common" />
              </el-form-item>
              <el-form-item label="镜像拉取 Secret">
                <el-input v-model="commonConfig.imagePullSecret" clearable placeholder="不需要时留空" />
              </el-form-item>
              <el-form-item label="控制面地址">
                <el-input v-model="commonConfig.controlPlaneURL" placeholder="例如 http://alert-forwarder.logging.svc:8080" />
              </el-form-item>
              <el-form-item label="数据库地址">
                <el-input v-model="commonConfig.dbHost" placeholder="例如 mysql.logging.svc" />
              </el-form-item>
              <el-form-item label="数据库端口">
                <el-input v-model="commonConfig.dbPort" placeholder="默认 3306" />
              </el-form-item>
              <el-form-item label="数据库用户">
                <el-input v-model="commonConfig.dbUser" placeholder="例如 root" />
              </el-form-item>
              <el-form-item label="数据库密码">
                <el-input v-model="commonConfig.dbPassword" type="password" placeholder="留空则继续使用应用自身默认值" />
              </el-form-item>
              <el-form-item label="Nacos 数据库名">
                <el-input v-model="commonConfig.nacosDBName" placeholder="例如 nacos" />
              </el-form-item>
              <el-form-item label="XXLJob 数据库名">
                <el-input v-model="commonConfig.xxlJobDBName" placeholder="例如 xxl_job" />
              </el-form-item>
              <el-form-item label="Apollo ConfigDB">
                <el-input v-model="commonConfig.apolloConfigDBName" placeholder="例如 apolloconfigdb" />
              </el-form-item>
              <el-form-item label="Apollo PortalDB">
                <el-input v-model="commonConfig.apolloPortalDBName" placeholder="例如 apolloportaldb" />
              </el-form-item>
            </div>
            <div class="inline-form__actions">
              <el-button type="primary" :loading="commonSaving" @click="saveCommonConfig">保存公共配置</el-button>
            </div>
          </el-form>
        </SectionCard>
      </el-tab-pane>

      <el-tab-pane label="安装记录" name="records">
        <SectionCard title="应用操作记录" description="记录应用安装、更新、预检和卸载结果。">
          <el-empty v-if="!state.deployments?.length" description="暂无安装记录" />
          <template v-else>
            <el-table :data="state.deployments" border class="marketplace-records-table">
              <el-table-column label="操作" width="110">
                <template #default="{ row }">{{ deploymentOperationText(row.operation) }}</template>
              </el-table-column>
              <el-table-column prop="status" label="状态" width="110">
                <template #default="{ row }">
                  <el-tag :type="row.status === 'success' ? 'success' : row.status === 'failed' ? 'danger' : 'warning'">
                    {{ deploymentStatusText(row.status) }}
                  </el-tag>
                </template>
              </el-table-column>
              <el-table-column prop="summary" label="结果" min-width="320" show-overflow-tooltip />
              <el-table-column label="时间" width="180">
                <template #default="{ row }">{{ formatBeijingTime(row.started_at) }}</template>
              </el-table-column>
            </el-table>

            <div class="marketplace-records-list">
              <article v-for="row in state.deployments" :key="row.id" class="marketplace-record-item">
                <div class="marketplace-record-item__header">
                  <strong>{{ deploymentOperationText(row.operation) }}</strong>
                  <el-tag :type="row.status === 'success' ? 'success' : row.status === 'failed' ? 'danger' : 'warning'">
                    {{ deploymentStatusText(row.status) }}
                  </el-tag>
                </div>
                <p>{{ row.summary }}</p>
                <time>{{ formatBeijingTime(row.started_at) }}</time>
              </article>
            </div>
          </template>
        </SectionCard>
      </el-tab-pane>
    </el-tabs>

    <el-drawer v-model="configVisible" :title="`${activeMonitoringApp?.label || ''} 配置`" size="min(620px, 92vw)">
      <el-form v-if="activeMonitoringApp" label-position="top">
        <div class="app-config-section">
          <h4>部署范围</h4>
          <div class="form-grid monitoring-form-grid">
            <el-form-item label="安装命名空间">
              <el-select v-model="appConfig.namespace" filterable allow-create>
                <el-option v-for="item in namespaceOptions" :key="item" :label="item" :value="item" />
              </el-select>
            </el-form-item>
            <el-form-item label="Service 类型">
              <el-select v-model="appConfig.serviceType">
                <el-option label="ClusterIP" value="ClusterIP" />
                <el-option label="NodePort" value="NodePort" />
                <el-option label="LoadBalancer" value="LoadBalancer" />
              </el-select>
            </el-form-item>
            <el-form-item label="镜像仓库">
              <el-input v-model="appConfig.imageRegistry" />
            </el-form-item>
            <el-form-item label="镜像拉取 Secret">
              <el-input v-model="appConfig.imagePullSecret" clearable placeholder="不需要时留空" />
            </el-form-item>
            <el-form-item label="StorageClass">
              <el-select v-model="appConfig.storageClass" filterable clearable allow-create placeholder="使用默认 StorageClass">
                <el-option v-for="item in storageClasses" :key="item" :label="item" :value="item" />
              </el-select>
            </el-form-item>
            <el-form-item label="控制面地址">
              <el-input v-model="appConfig.controlPlaneURL" />
            </el-form-item>
          </div>
        </div>

        <div class="app-config-section">
          <h4>镜像版本</h4>
          <el-form-item :label="`${activeMonitoringApp.label} 镜像`">
            <el-input v-model="appConfig.image" />
          </el-form-item>
        </div>

        <div v-if="activeMonitoringApp.key === 'redis_exporter'" class="app-config-section">
          <h4>Redis 连接</h4>
          <div class="form-grid monitoring-form-grid">
            <el-form-item label="Redis 地址">
              <el-input v-model="appConfig.redisAddress" placeholder="例如 redis://redis:6379" />
            </el-form-item>
            <el-form-item label="密码 Secret 名称">
              <el-input v-model="appConfig.redisPasswordSecretName" clearable placeholder="留空表示不设置密码" />
            </el-form-item>
            <el-form-item label="密码 Secret 键">
              <el-input v-model="appConfig.redisPasswordSecretKey" placeholder="REDIS_PASSWORD" />
            </el-form-item>
            <el-form-item label="跳过延迟直方图">
              <el-switch v-model="appConfig.redisSkipLatencyHistogram" />
            </el-form-item>
          </div>
        </div>

        <div v-if="activeMonitoringApp.storageKey" class="app-config-section">
          <h4>持久化存储</h4>
          <el-form-item :label="activeMonitoringApp.storageLabel">
            <el-input v-model="appConfig.storageSize" placeholder="例如 10Gi" />
          </el-form-item>
        </div>

        <div v-if="activeMonitoringApp.resourceKey" class="app-config-section">
          <h4>资源规格</h4>
          <div class="form-grid monitoring-form-grid monitoring-form-grid--four">
            <el-form-item label="请求 CPU"><el-input v-model="appConfig.resources.request_cpu" /></el-form-item>
            <el-form-item label="请求内存"><el-input v-model="appConfig.resources.request_memory" /></el-form-item>
            <el-form-item label="限制 CPU"><el-input v-model="appConfig.resources.limit_cpu" /></el-form-item>
            <el-form-item label="限制内存"><el-input v-model="appConfig.resources.limit_memory" /></el-form-item>
          </div>
        </div>
      </el-form>

      <template #footer>
        <el-button @click="configVisible = false">取消</el-button>
        <el-button type="primary" :loading="configSaving" @click="saveMonitoringConfig">保存配置</el-button>
      </template>
    </el-drawer>

    <el-drawer v-model="manifestVisible" :title="`${activeManifestTitle} 安装清单`" size="min(900px, 96vw)">
      <div class="app-manifest-toolbar">
        <el-tag :type="manifestUsesGenerated ? 'info' : 'warning'">{{ manifestUsesGenerated ? '自动生成' : '自定义 YAML' }}</el-tag>
        <div>
          <el-button size="small" :loading="manifestLoading" @click="restoreMonitoringManifest">恢复自动生成</el-button>
          <el-button size="small" :loading="manifestValidating" @click="validateMonitoringManifest">校验清单</el-button>
        </div>
      </div>
      <CodeEditorField
        v-model="manifestEditor"
        language="yaml"
        class="app-manifest-editor"
        min-height="520px"
        max-height="760px"
        placeholder="粘贴或编辑安装清单 YAML"
        @update:modelValue="manifestUsesGenerated = false"
      />
      <template #footer>
        <el-button @click="manifestVisible = false">取消</el-button>
        <el-button type="primary" :loading="manifestSaving" @click="saveMonitoringManifest">保存清单</el-button>
      </template>
    </el-drawer>

    <el-drawer v-model="applicationEditorVisible" :title="applicationEditorTitle" size="min(980px, 96vw)">
      <div v-if="applicationEditor" class="application-editor">
        <section class="app-config-section">
          <h4>基础信息</h4>
          <div class="form-grid monitoring-form-grid monitoring-form-grid--three">
            <el-form-item label="应用标识">
              <el-input v-model="applicationEditor.key" :disabled="applicationEditor.builtIn" placeholder="例如 custom-nacos" />
            </el-form-item>
            <el-form-item label="应用名称">
              <el-input v-model="applicationEditor.name" :disabled="applicationEditor.builtIn" placeholder="例如 Nacos UAT" />
            </el-form-item>
            <el-form-item label="分类">
              <el-input v-model="applicationEditor.category" :disabled="applicationEditor.builtIn" placeholder="例如 配置中心" />
            </el-form-item>
            <el-form-item label="启用状态">
              <el-switch v-model="applicationEditor.enabled" active-text="已启用" inactive-text="仅保存模板" />
            </el-form-item>
            <el-form-item label="依赖应用" class="config-grid__span-2">
              <el-input
                v-model="applicationEditor.dependenciesText"
                type="textarea"
                :rows="2"
                placeholder="每行一个应用标识，例如 zookeeper"
              />
            </el-form-item>
            <el-form-item label="说明" class="full-width">
              <el-input
                v-model="applicationEditor.description"
                type="textarea"
                :rows="3"
                placeholder="建议说明部署用途、访问方式、数据库依赖、账号来源和注意事项。"
              />
            </el-form-item>
          </div>
        </section>

        <section v-if="!applicationEditor.builtIn" class="app-config-section">
          <div class="application-editor__header">
            <div>
              <h4>配置面板</h4>
              <p>这里展示自动识别或手工维护的高频参数。后续换项目时优先改这里，不用每次都回到 YAML 里找字段。</p>
            </div>
            <el-button size="small" plain @click="addParameterRow">新增参数</el-button>
          </div>
          <div v-if="applicationEditorVisibleParameters.length" class="application-parameter-grid">
            <div v-for="row in applicationEditorVisibleParameters" :key="`panel-${row.__editorIndex}-${row.key}`" class="application-parameter-card">
              <div class="application-parameter-card__head">
                <strong>{{ row.label || row.key || `参数 ${row.__editorIndex + 1}` }}</strong>
                <span>{{ row.key || '未命名' }}</span>
              </div>
              <el-input
                v-if="row.type !== 'password' && row.type !== 'textarea'"
                v-model="row.value"
                :placeholder="row.default || row.description || '填写参数值'"
              />
              <el-input
                v-else-if="row.type === 'textarea'"
                v-model="row.value"
                type="textarea"
                :rows="6"
                :placeholder="row.default || row.description || '填写参数值'"
              />
              <el-input
                v-else
                v-model="row.value"
                type="password"
                show-password
                :placeholder="row.default || row.description || '填写参数值'"
              />
              <p>{{ row.description || '未填写说明，可在下方参数定义中补充。' }}</p>
            </div>
          </div>
          <el-empty v-else description="当前还没有参数面板。可以直接上传 YAML 并自动识别，或者手工新增参数。" />
        </section>

        <section class="app-config-section">
          <div class="application-editor__header">
            <div>
              <h4>参数定义</h4>
              <p v-if="applicationEditor.builtIn">标准中间件模板这里只展示当前应用独有、需要单独维护的参数；与公共配置重复的字段会自动继承，不再重复展示。</p>
              <p v-else>这里决定配置面板怎么渲染。你可以补充中文标签、类型和默认值，也可以删除不想暴露到面板的字段。</p>
            </div>
            <el-button size="small" plain @click="addParameterRow">新增参数</el-button>
          </div>
          <el-empty
            v-if="applicationEditor.builtIn && !applicationEditorVisibleParameters.length"
            description="当前模板参数已经由公共配置托管，请在公共配置中按环境维护。"
          />
          <el-table v-else :data="applicationEditorVisibleParameters" border class="application-definition-table">
            <el-table-column label="参数键" min-width="160">
              <template #default="{ row }">
                <el-input v-model="row.key" placeholder="例如 db_host" />
              </template>
            </el-table-column>
            <el-table-column label="中文标签" min-width="160">
              <template #default="{ row }">
                <el-input v-model="row.label" placeholder="例如 数据库地址" />
              </template>
            </el-table-column>
            <el-table-column label="类型" width="130">
              <template #default="{ row }">
                <el-select v-model="row.type">
                  <el-option label="文本" value="text" />
                  <el-option label="多行文本" value="textarea" />
                  <el-option label="数字" value="number" />
                  <el-option label="密码" value="password" />
                  <el-option label="布尔" value="bool" />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column label="默认值" min-width="160">
              <template #default="{ row }">
                <el-input v-if="row.type !== 'textarea'" v-model="row.default" placeholder="留空表示没有默认值" />
                <el-input v-else v-model="row.default" type="textarea" :rows="5" placeholder="留空表示没有默认值" />
              </template>
            </el-table-column>
            <el-table-column label="当前值" min-width="180">
              <template #default="{ row }">
                <el-input v-if="row.type !== 'password' && row.type !== 'textarea'" v-model="row.value" placeholder="当前环境值" />
                <el-input v-else-if="row.type === 'textarea'" v-model="row.value" type="textarea" :rows="5" placeholder="当前环境值" />
                <el-input v-else v-model="row.value" type="password" show-password placeholder="当前环境值" />
              </template>
            </el-table-column>
            <el-table-column label="必填" width="90">
              <template #default="{ row }">
                <el-switch v-model="row.required" />
              </template>
            </el-table-column>
            <el-table-column label="说明" min-width="220">
              <template #default="{ row }">
                <el-input v-model="row.description" placeholder="这个参数会在什么场景下经常改" />
              </template>
            </el-table-column>
            <el-table-column label="操作" width="90" fixed="right">
              <template #default="{ row }">
                <el-button text type="danger" @click="removeParameterRow(row.__editorIndex)">删除</el-button>
              </template>
            </el-table-column>
          </el-table>
        </section>

        <section v-if="!applicationEditor.builtIn" class="app-config-section">
          <div class="application-editor__header">
            <div>
              <h4>YAML 模板</h4>
              <p>支持直接粘贴或上传项目 YAML。建议导入后点击“识别常改字段”，把镜像、地址、密码、容量等抽成上面的配置面板。</p>
            </div>
            <div class="application-editor__actions">
              <el-button size="small" @click="triggerYAMLUpload">上传 YAML</el-button>
              <el-button size="small" :loading="parameterizing" @click="parameterizeEditorYAML">识别常改字段</el-button>
              <el-button size="small" :loading="appValidating" @click="validateApplicationEditor">校验应用</el-button>
            </div>
          </div>
          <CodeEditorField
            v-model="applicationEditor.manifest"
            language="yaml"
            class="app-manifest-editor"
            min-height="480px"
            max-height="760px"
            placeholder="粘贴或上传 Kubernetes YAML 清单"
          />
        </section>

        <section v-if="nginxConfigParameter" class="app-config-section">
          <div class="application-editor__header">
            <div>
              <h4>Nginx 配置</h4>
              <p>`default.conf` 单独使用大编辑器维护，适合直接编写 location、proxy_pass、静态资源和缓存规则。</p>
            </div>
          </div>
          <CodeEditorField
            v-model="nginxConfigParameter.value"
            language="nginx"
            class="app-manifest-editor"
            min-height="360px"
            max-height="640px"
            :placeholder="nginxConfigParameter.default || '填写 default.conf 内容'"
          />
        </section>

      </div>

      <template #footer>
        <el-button @click="applicationEditorVisible = false">取消</el-button>
        <el-button
          v-if="applicationEditor && !applicationEditor.builtIn && !applicationEditor.isNew"
          type="danger"
          plain
          :loading="deletingApp"
          @click="deleteCurrentEditorApplication"
        >
          删除目录项
        </el-button>
        <el-button type="primary" :loading="appSaving" @click="saveApplicationEditor">保存应用</el-button>
      </template>
    </el-drawer>

    <el-dialog v-model="installDialogVisible" :title="installDialogTitle" width="520px">
      <div class="application-install-dialog">
        <p class="help-text">{{ installDialogHelpText }}</p>
        <el-form label-position="top">
          <el-form-item label="目标环境">
            <el-select v-model="installTarget.environment" placeholder="选择环境">
              <el-option
                v-for="item in commonEnvironmentOptions"
                :key="item.key"
                :label="item.label"
                :value="item.key"
              />
            </el-select>
          </el-form-item>
          <el-alert
            v-if="installEnvironmentSummary"
            type="info"
            :closable="false"
            :title="`命名空间：${installEnvironmentSummary.namespace || '未配置'}`"
            :description="installEnvironmentSummary.description"
          />
        </el-form>
      </div>
      <template #footer>
        <el-button @click="installDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="installSubmitting" @click="confirmEnvironmentAction">{{ installDialogConfirmText }}</el-button>
      </template>
    </el-dialog>

    <input ref="yamlUploadInput" type="file" accept=".yaml,.yml,text/yaml,text/plain" class="application-upload-input" @change="handleYAMLFileChange" />
    <input ref="directoryUploadInput" type="file" webkitdirectory directory multiple class="application-upload-input" @change="handleDirectoryFileChange" />
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { apiGet, apiPost } from '../../../api/client'
import CodeEditorField from '../../../components/CodeEditorField.vue'
import SectionCard from '../../../components/SectionCard.vue'

const loading = ref(false)
const checking = ref(false)
const bulkInstalling = ref(false)
const configSaving = ref(false)
const commonSaving = ref(false)
const configVisible = ref(false)
const manifestVisible = ref(false)
const manifestLoading = ref(false)
const manifestSaving = ref(false)
const manifestValidating = ref(false)
const applicationEditorVisible = ref(false)
const appSaving = ref(false)
const appValidating = ref(false)
const parameterizing = ref(false)
const importingDirectory = ref(false)
const deletingApp = ref(false)
const installDialogVisible = ref(false)
const installSubmitting = ref(false)
const pageTab = ref('monitoring')
const manifestUsesGenerated = ref(true)
const manifestEditor = ref('')
const operatingKey = ref('')
const operatingGroupKey = ref('')
const yamlUploadInput = ref(null)
const directoryUploadInput = ref(null)
const form = ref(null)
const catalog = ref({})
const stackStatus = ref(null)
const preflightResult = ref(null)
const namespaceOptions = ref([])
const storageClasses = ref([])
const activeMonitoringApp = ref(null)
const activeManifestApp = ref(null)
const applicationEditor = ref(null)
const lastSelectedCommonEnvironment = ref('')
const installTarget = reactive({
  item: null,
  items: [],
  label: '',
  mode: 'install',
  subject: 'application',
  busyKey: '',
  isApplication: true,
  environment: ''
})
const commonConfig = reactive({
  selectedEnvironment: '',
  environments: [],
  environmentName: '',
  namespace: '',
  controlPlaneURL: '',
  imageRegistry: '',
  imagePullSecret: '',
  storageClass: '',
  serviceType: 'ClusterIP',
  dbHost: '',
  dbPort: '3306',
  dbUser: 'root',
  dbPassword: '',
  nacosDBName: 'nacos',
  xxlJobDBName: 'xxl_job',
  apolloConfigDBName: 'apolloconfigdb',
  apolloPortalDBName: 'apolloportaldb'
})

const state = reactive({
  active_revision_id: 0,
  active_revision: null,
  revisions: [],
  deployments: []
})

const appConfig = reactive({
  namespace: '',
  controlPlaneURL: '',
  imageRegistry: '',
  imagePullSecret: '',
  storageClass: '',
  serviceType: '',
  image: '',
  storageSize: '',
  resources: emptyResources(),
  redisAddress: '',
  redisPasswordSecretName: '',
  redisPasswordSecretKey: '',
  redisSkipLatencyHistogram: true
})

const monitoringItems = [
  {
    key: 'vmagent',
    component: 'vmagent',
    label: 'vmagent',
    category: '指标采集',
    description: '发现采集目标并将指标可靠写入 VictoriaMetrics。',
    dependencies: ['victoria_metrics'],
    storageKey: 'vmagent_queue_size',
    storageLabel: '缓冲队列数据卷',
    resourceKey: 'vmagent'
  },
  {
    key: 'victoria_metrics',
    component: 'victoria-metrics',
    label: 'VictoriaMetrics',
    category: '指标存储',
    description: '存储和查询集群、节点、中间件与微服务时序指标。',
    dependencies: [],
    storageKey: 'victoria_metrics_size',
    storageLabel: '指标数据卷',
    resourceKey: 'victoria_metrics'
  },
  {
    key: 'vmalert',
    component: 'vmalert',
    label: 'vmalert',
    category: '告警计算',
    description: '执行 MetricsQL 告警规则和记录规则。',
    dependencies: ['victoria_metrics', 'alertmanager'],
    resourceKey: 'vmalert'
  },
  {
    key: 'alertmanager',
    component: 'alertmanager',
    label: 'Alertmanager',
    category: '告警路由',
    description: '完成告警聚合、路由、抑制和恢复通知。',
    dependencies: [],
    storageKey: 'alertmanager_size',
    storageLabel: '告警状态数据卷',
    resourceKey: 'alertmanager'
  },
  {
    key: 'kube_state_metrics',
    component: 'kube-state-metrics',
    label: 'kube-state-metrics',
    category: '集群采集',
    description: '生成 Kubernetes 工作负载和对象状态指标。',
    dependencies: [],
    resourceKey: 'kube_state_metrics'
  },
  {
    key: 'node_exporter',
    component: 'node-exporter',
    label: 'node-exporter',
    category: '节点采集',
    description: '采集节点 CPU、内存、磁盘和网络指标。',
    dependencies: [],
    resourceKey: 'node_exporter'
  },
  {
    key: 'grafana',
    component: 'grafana',
    label: 'Grafana',
    category: '数据展示',
    description: '集中展示指标、日志和监控仪表盘。',
    dependencies: [],
    storageKey: 'grafana_size',
    storageLabel: 'Grafana 数据卷',
    resourceKey: 'grafana'
  },
  {
    key: 'loki',
    component: 'loki',
    label: 'Loki',
    category: '日志存储',
    description: '集中存储和查询 Kubernetes 容器日志。',
    dependencies: [],
    storageKey: 'loki_size',
    storageLabel: '日志数据卷',
    resourceKey: 'loki'
  },
  {
    key: 'alloy',
    component: 'alloy',
    label: 'Grafana Alloy',
    category: '日志采集',
    description: '采集节点上的容器日志并写入 Loki。',
    dependencies: ['loki'],
    resourceKey: 'alloy'
  },
  {
    key: 'metrics_server',
    component: 'metrics-server',
    label: 'metrics-server',
    category: '资源指标',
    description: '为 kubectl top 和 HPA 提供 Kubernetes 资源指标。',
    dependencies: [],
    resourceKey: 'metrics_server'
  },
  {
    key: 'redis_exporter',
    component: 'redis-exporter',
    label: 'redis-exporter',
    category: '中间件采集',
    description: '采集 Redis 可用性、内存、连接数和 Key 淘汰等指标。',
    dependencies: [],
    resourceKey: 'redis_exporter'
  }
]

const monitoringGroupDefinitions = [
  {
    key: 'metrics-alerting',
    label: '指标与告警',
    description: '指标存储、采集、规则计算与告警聚合。',
    applications: ['victoria_metrics', 'vmagent', 'vmalert', 'alertmanager']
  },
  {
    key: 'kubernetes-collectors',
    label: 'Kubernetes 采集',
    description: '工作负载状态、节点资源和 Kubernetes 资源指标。',
    applications: ['kube_state_metrics', 'node_exporter', 'metrics_server']
  },
  {
    key: 'middleware-collectors',
    label: '中间件采集',
    description: '采集中间件 exporter 与运行状态指标。',
    applications: ['redis_exporter']
  },
  {
    key: 'logs-visualization',
    label: '日志与可视化',
    description: '容器日志采集、日志存储和统一数据展示。',
    applications: ['loki', 'alloy', 'grafana']
  }
]

const monitoringGroups = computed(() =>
  monitoringGroupDefinitions.map((group) => ({
    ...group,
    items: group.applications.map((key) => monitoringItems.find((item) => item.key === key)).filter(Boolean)
  }))
)

const currentNamespace = computed(() => form.value?.stack?.namespace || '-')

const enabledMonitoringCount = computed(() => monitoringItems.filter((item) => isMonitoringInstalled(item)).length)
const enabledApplicationCount = computed(() => countEnabledApplications(form.value))
const enabledResourceCount = computed(() => enabledMonitoringCount.value + enabledApplicationCount.value)
const allMonitoringInstalled = computed(() => monitoringItems.every(isMonitoringInstalled))
const busy = computed(() => Boolean(
  operatingKey.value ||
  operatingGroupKey.value ||
  bulkInstalling.value ||
  commonSaving.value ||
  appSaving.value ||
  configSaving.value ||
  manifestSaving.value ||
  deletingApp.value ||
  importingDirectory.value ||
  installSubmitting.value
))

const standardGroups = computed(() => {
  const grouped = new Map()
  Object.keys(catalog.value)
    .sort((left, right) => left.localeCompare(right, 'zh-CN'))
    .forEach((key) => {
      const app = resolveApplicationSpec(key)
      if (!app) {
        return
      }
      const category = app.category || '未分类'
      if (!grouped.has(category)) {
        grouped.set(category, [])
      }
      grouped.get(category).push(app)
    })

  return Array.from(grouped.entries()).map(([label, items]) => ({
    key: label,
    label,
    description: `${label}类标准模板共 ${items.length} 项，可按项目另存一份环境配置。`,
    items
  }))
})

const customApplications = computed(() => {
  if (!form.value?.stack?.applications) {
    return []
  }
  return Object.keys(form.value.stack.applications)
    .filter((key) => !catalog.value[key])
    .map((key) => resolveApplicationSpec(key))
    .filter(Boolean)
    .sort((left, right) => (left.name || left.key).localeCompare(right.name || right.key, 'zh-CN'))
})

const applicationEditorTitle = computed(() => {
  if (!applicationEditor.value) {
    return '应用配置'
  }
  if (applicationEditor.value.builtIn) {
    return `${applicationEditor.value.name || applicationEditor.value.key} 标准模板`
  }
  return applicationEditor.value.isNew ? '新增自定义应用' : `编辑 ${applicationEditor.value.name || applicationEditor.value.key}`
})

const activeManifestTitle = computed(() => {
  if (!activeManifestApp.value) {
    return ''
  }
  return activeManifestApp.value.label || activeManifestApp.value.name || activeManifestApp.value.key || ''
})

const commonManagedParameterKeys = new Set([
  'namespace',
  'service_type',
  'storage_class',
  'db_host',
  'db_port',
  'db_user',
  'db_password',
  'image_registry',
  'image_pull_secret',
  'control_plane_url'
])

const appSpecificCommonManagedKeys = {
  apollo: new Set(['config_db_name', 'portal_db_name']),
  nacos: new Set(['db_name']),
  xxljob: new Set(['db_name'])
}

function isCommonManagedBuiltInParameter(applicationKey, parameterKey) {
  const normalizedAppKey = String(applicationKey || '').trim()
  const normalizedKey = String(parameterKey || '').trim()
  if (!normalizedAppKey || !normalizedKey) {
    return false
  }
  if (normalizedAppKey === 'nginx' && normalizedKey === 'config_default_conf') {
    return true
  }
  if (commonManagedParameterKeys.has(normalizedKey)) {
    return true
  }
  return Boolean(appSpecificCommonManagedKeys[normalizedAppKey]?.has(normalizedKey))
}

const applicationEditorVisibleParameters = computed(() => {
  const rows = applicationEditor.value?.parameters || []
  return rows
    .map((item, index) => {
      item.__editorIndex = index
      return item
    })
    .filter((item) => {
      if (!applicationEditor.value?.builtIn) {
        return true
      }
      return !isCommonManagedBuiltInParameter(applicationEditor.value?.key, item?.key)
    })
})

const nginxConfigParameter = computed(() => {
  if (!applicationEditor.value?.builtIn || applicationEditor.value?.key !== 'nginx') {
    return null
  }
  return applicationEditor.value.parameters.find((item) => String(item?.key || '').trim() === 'config_default_conf') || null
})

const clusterCheckState = computed(() => {
  if (!preflightResult.value) {
    return { text: '尚未检查', type: 'info' }
  }
  const denied = (preflightResult.value.permissions || []).filter((item) => !item.allowed).length
  if (!preflightResult.value.connected) {
    return { text: '连接失败', type: 'danger' }
  }
  if (denied > 0 || (preflightResult.value.warnings || []).length > 0) {
    return { text: '需要处理', type: 'warning' }
  }
  return { text: '检查通过', type: 'success' }
})

const statusText = computed(() => {
  if (!enabledResourceCount.value) {
    return '尚未部署'
  }
  if (!stackStatus.value) {
    return '配置已生效'
  }
  if (stackStatus.value.pod_count > 0 && stackStatus.value.pod_count === stackStatus.value.ready_count) {
    return '运行正常'
  }
  return '部分组件待就绪'
})

const commonEnvironmentOptions = computed(() => commonConfig.environments.map((item, index) => ({
  key: item.key,
  label: item.key === commonConfig.selectedEnvironment
    ? (commonConfig.environmentName || item.name || `环境 ${index + 1}`)
    : (item.name || `环境 ${index + 1}`)
})))

const installEnvironmentSummary = computed(() => {
  const environment = commonConfig.environments.find((item) => item.key === installTarget.environment)
  if (!environment) {
    return null
  }
  const details = []
  if (environment.serviceType) {
    details.push(`Service 类型：${environment.serviceType}`)
  }
  if (environment.dbHost) {
    details.push(`数据库：${environment.dbHost}${environment.dbPort ? `:${environment.dbPort}` : ''}`)
  }
  return {
    namespace: environment.namespace || '',
    description: details.join('；') || '安装时会自动套用该环境的公共参数。'
  }
})

const installDialogTitle = computed(() => installTarget.mode === 'uninstall' ? '选择卸载环境' : '选择部署环境')

const installDialogConfirmText = computed(() => installTarget.mode === 'uninstall' ? '确认卸载' : '确认安装/更新')

const installDialogHelpText = computed(() => {
  if (installTarget.mode === 'uninstall') {
    return '同一套模板可能部署在多个环境。这里选择本次要卸载的目标环境，只会删除该环境下选中的资源。'
  }
  if (installTarget.subject === 'monitoring') {
    return '监控套件模板可以复用到不同环境。这里选择本次安装或更新的目标环境，命名空间和公共参数会自动取该环境配置。'
  }
  return '同一套应用目录可以复用到不同环境。这里选择本次安装或更新的目标环境，命名空间和公共数据库参数会自动取该环境配置。'
})

function emptyResources() {
  return { request_cpu: '', request_memory: '', limit_cpu: '', limit_memory: '' }
}

function clone(value) {
  return JSON.parse(JSON.stringify(value))
}

function normalizeOptionValues(options) {
  return (options || [])
    .map((item) => {
      if (typeof item === 'string') {
        return item.trim()
      }
      if (item && typeof item === 'object') {
        return String(item.Value || '').trim()
      }
      return ''
    })
    .filter(Boolean)
}

function resolveRegistryImage(registry, image) {
  const normalizedRegistry = String(registry || '').trim().replace(/\/+$/, '')
  const normalizedImage = String(image || '').trim().replace(/^\/+/, '')
  if (!normalizedImage) {
    return ''
  }
  const firstPart = normalizedImage.split('/', 1)[0]
  if (normalizedImage.includes('/') && (firstPart.includes('.') || firstPart.includes(':') || firstPart === 'localhost')) {
    return normalizedImage
  }
  return normalizedRegistry ? `${normalizedRegistry}/${normalizedImage}` : normalizedImage
}

function normalizeCommonEnvironmentDraft(input = {}, fallback = {}) {
  const database = input.database || {}
  const fallbackDatabase = fallback.database || {}
  return {
    key: String(input.key || fallback.key || '').trim(),
    name: String(input.name || fallback.name || '').trim(),
    namespace: String(input.namespace || fallback.namespace || '').trim(),
    controlPlaneURL: String(input.control_plane_url || input.controlPlaneURL || fallback.controlPlaneURL || '').trim(),
    imageRegistry: String(input.image_registry || input.imageRegistry || fallback.imageRegistry || '').trim(),
    imagePullSecret: String(input.image_pull_secret || input.imagePullSecret || fallback.imagePullSecret || '').trim(),
    storageClass: String(input.storage_class || input.storageClass || fallback.storageClass || '').trim(),
    serviceType: String(input.service_type || input.serviceType || fallback.serviceType || 'ClusterIP').trim() || 'ClusterIP',
    dbHost: String(database.host ?? input.dbHost ?? fallback.dbHost ?? '').trim(),
    dbPort: String(database.port ?? input.dbPort ?? fallback.dbPort ?? '3306').trim() || '3306',
    dbUser: String(database.user ?? input.dbUser ?? fallback.dbUser ?? 'root').trim() || 'root',
    dbPassword: String(database.password ?? input.dbPassword ?? fallback.dbPassword ?? '').trim(),
    nacosDBName: String(database.nacos_db_name ?? input.nacosDBName ?? fallback.nacosDBName ?? 'nacos').trim() || 'nacos',
    xxlJobDBName: String(database.xxljob_db_name ?? input.xxlJobDBName ?? fallback.xxlJobDBName ?? 'xxl_job').trim() || 'xxl_job',
    apolloConfigDBName: String(database.apollo_config_db_name ?? input.apolloConfigDBName ?? fallback.apolloConfigDBName ?? 'apolloconfigdb').trim() || 'apolloconfigdb',
    apolloPortalDBName: String(database.apollo_portal_db_name ?? input.apolloPortalDBName ?? fallback.apolloPortalDBName ?? 'apolloportaldb').trim() || 'apolloportaldb'
  }
}

function buildLegacyCommonEnvironment(config = {}) {
  return normalizeCommonEnvironmentDraft({
    key: 'default',
    name: '默认环境',
    namespace: config?.stack?.common?.default_namespace || config?.stack?.namespace || '',
    control_plane_url: config?.stack?.control_plane_url || '',
    image_registry: config?.stack?.image_registry || '',
    image_pull_secret: config?.stack?.image_pull_secret || '',
    storage_class: config?.stack?.storage_class || '',
    service_type: config?.stack?.service_type || 'ClusterIP',
    database: config?.stack?.common?.database || {}
  })
}

function readCommonEnvironmentProfiles(config = {}) {
  const environments = config?.stack?.common?.environments
  if (Array.isArray(environments) && environments.length) {
    return environments.map((item) => normalizeCommonEnvironmentDraft(item))
  }
  return [buildLegacyCommonEnvironment(config)]
}

function sanitizeCommonEnvironmentDrafts(items = []) {
  const seen = new Set()
  return items.map((item, index) => {
    const environment = normalizeCommonEnvironmentDraft(item)
    environment.name = environment.name || `环境 ${index + 1}`
    const baseKey = normalizeKey(environment.key || environment.name) || `environment-${index + 1}`
    let key = baseKey
    let suffix = 2
    while (seen.has(key)) {
      key = `${baseKey}-${suffix}`
      suffix += 1
    }
    seen.add(key)
    environment.key = key
    return environment
  })
}

function syncSelectedCommonEnvironmentDraft(key = lastSelectedCommonEnvironment.value || commonConfig.selectedEnvironment) {
  if (!key) {
    return
  }
  const index = commonConfig.environments.findIndex((item) => item.key === key)
  if (index < 0) {
    return
  }
  commonConfig.environments.splice(index, 1, normalizeCommonEnvironmentDraft({
    ...commonConfig.environments[index],
    name: commonConfig.environmentName,
    namespace: commonConfig.namespace,
    controlPlaneURL: commonConfig.controlPlaneURL,
    imageRegistry: commonConfig.imageRegistry,
    imagePullSecret: commonConfig.imagePullSecret,
    storageClass: commonConfig.storageClass,
    serviceType: commonConfig.serviceType,
    dbHost: commonConfig.dbHost,
    dbPort: commonConfig.dbPort,
    dbUser: commonConfig.dbUser,
    dbPassword: commonConfig.dbPassword,
    nacosDBName: commonConfig.nacosDBName,
    xxlJobDBName: commonConfig.xxlJobDBName,
    apolloConfigDBName: commonConfig.apolloConfigDBName,
    apolloPortalDBName: commonConfig.apolloPortalDBName
  }))
}

function loadSelectedCommonEnvironmentDraft(key = commonConfig.selectedEnvironment) {
  if (!commonConfig.environments.length) {
    return
  }
  const environment = commonConfig.environments.find((item) => item.key === key) || commonConfig.environments[0]
  commonConfig.selectedEnvironment = environment.key
  lastSelectedCommonEnvironment.value = environment.key
  Object.assign(commonConfig, {
    environmentName: environment.name,
    namespace: environment.namespace,
    controlPlaneURL: environment.controlPlaneURL,
    imageRegistry: environment.imageRegistry,
    imagePullSecret: environment.imagePullSecret,
    storageClass: environment.storageClass,
    serviceType: environment.serviceType || 'ClusterIP',
    dbHost: environment.dbHost,
    dbPort: environment.dbPort || '3306',
    dbUser: environment.dbUser || 'root',
    dbPassword: environment.dbPassword,
    nacosDBName: environment.nacosDBName || 'nacos',
    xxlJobDBName: environment.xxlJobDBName || 'xxl_job',
    apolloConfigDBName: environment.apolloConfigDBName || 'apolloconfigdb',
    apolloPortalDBName: environment.apolloPortalDBName || 'apolloportaldb'
  })
}

function buildEnvironmentDraft(name = '') {
  return normalizeCommonEnvironmentDraft({
    key: normalizeKey(name) || `environment-${Date.now()}`,
    name: name || `环境 ${commonConfig.environments.length + 1}`,
    serviceType: 'ClusterIP'
  }, {
    dbPort: '3306',
    dbUser: 'root',
    nacosDBName: 'nacos',
    xxlJobDBName: 'xxl_job',
    apolloConfigDBName: 'apolloconfigdb',
    apolloPortalDBName: 'apolloportaldb'
  })
}

function handleCommonEnvironmentChange(nextKey) {
  syncSelectedCommonEnvironmentDraft(lastSelectedCommonEnvironment.value)
  loadSelectedCommonEnvironmentDraft(nextKey)
}

function addCommonEnvironment() {
  syncSelectedCommonEnvironmentDraft()
  const current = commonConfig.environments.find((item) => item.key === commonConfig.selectedEnvironment)
  const draft = normalizeCommonEnvironmentDraft({
    ...(current || buildEnvironmentDraft()),
    key: '',
    name: `环境 ${commonConfig.environments.length + 1}`
  })
  commonConfig.environments = sanitizeCommonEnvironmentDrafts([...commonConfig.environments, draft])
  const next = commonConfig.environments[commonConfig.environments.length - 1]
  loadSelectedCommonEnvironmentDraft(next.key)
}

function removeCommonEnvironment() {
  if (commonConfig.environments.length <= 1) {
    ElMessage.warning('至少保留一套环境配置')
    return
  }
  syncSelectedCommonEnvironmentDraft()
  const index = commonConfig.environments.findIndex((item) => item.key === commonConfig.selectedEnvironment)
  if (index < 0) {
    return
  }
  commonConfig.environments.splice(index, 1)
  const fallback = commonConfig.environments[Math.max(0, index - 1)] || commonConfig.environments[0]
  loadSelectedCommonEnvironmentDraft(fallback.key)
}

function resolveConfiguredCommonEnvironment(common = {}, key = '') {
  const environments = Array.isArray(common?.environments) && common.environments.length
    ? common.environments
    : [buildLegacyCommonEnvironment({ stack: { common, namespace: common?.default_namespace || '' } })]
  const selectedKey = key || common?.selected_environment
  return environments.find((item) => String(item.key || '').trim() === String(selectedKey || '').trim())
    || environments[0]
    || null
}

function buildCommonConfigPayload() {
  syncSelectedCommonEnvironmentDraft()
  const environments = sanitizeCommonEnvironmentDrafts(commonConfig.environments)
  const selectedEnvironment = environments.find((item) => item.key === commonConfig.selectedEnvironment)?.key || environments[0]?.key || ''
  const active = environments.find((item) => item.key === selectedEnvironment) || environments[0] || buildEnvironmentDraft('默认环境')
  commonConfig.environments = environments
  commonConfig.selectedEnvironment = selectedEnvironment
  lastSelectedCommonEnvironment.value = selectedEnvironment
  return {
    selected_environment: selectedEnvironment,
    environments: environments.map((item) => ({
      key: item.key,
      name: item.name,
      namespace: item.namespace,
      control_plane_url: item.controlPlaneURL,
      image_registry: item.imageRegistry,
      image_pull_secret: item.imagePullSecret,
      storage_class: item.storageClass,
      service_type: item.serviceType,
      database: {
        host: item.dbHost,
        port: item.dbPort,
        user: item.dbUser,
        password: item.dbPassword,
        nacos_db_name: item.nacosDBName,
        xxljob_db_name: item.xxlJobDBName,
        apollo_config_db_name: item.apolloConfigDBName,
        apollo_portal_db_name: item.apolloPortalDBName
      }
    })),
    default_namespace: active.namespace,
    database: {
      host: active.dbHost,
      port: active.dbPort,
      user: active.dbUser,
      password: active.dbPassword,
      nacos_db_name: active.nacosDBName,
      xxljob_db_name: active.xxlJobDBName,
      apollo_config_db_name: active.apolloConfigDBName,
      apollo_portal_db_name: active.apolloPortalDBName
    }
  }
}

function applyCommonConfigToPayload(target) {
  const payload = buildCommonConfigPayload()
  target.stack.common = payload
  const active = resolveConfiguredCommonEnvironment(payload, payload.selected_environment)
  if (active) {
    target.stack.control_plane_url = active.control_plane_url || ''
    target.stack.image_registry = active.image_registry || ''
    target.stack.image_pull_secret = active.image_pull_secret || ''
    target.stack.storage_class = active.storage_class || ''
    target.stack.service_type = active.service_type || 'ClusterIP'
  }
  return payload
}

function applyCommonEnvironmentToPayload(target, environmentKey) {
  const environment = resolveConfiguredCommonEnvironment(target?.stack?.common, environmentKey)
  if (!environment) {
    return null
  }
  target.stack.common.selected_environment = environment.key
  target.stack.common.default_namespace = environment.namespace || ''
  target.stack.common.database = clone(environment.database || {})
  return environment
}

function normalizeState(payload) {
  state.active_revision_id = payload.active_revision_id || 0
  state.active_revision = payload.active_revision || null
  state.revisions = payload.revisions || []
  state.deployments = payload.deployments || []
  catalog.value = clone(payload.catalog || {})
  const next = clone(payload.config || {})
  next.stack ||= {}
  next.stack.monitoring_components ||= {}
  next.stack.manifests ||= {}
  next.stack.applications ||= {}
  next.stack.modules ||= {}
  next.stack.common ||= {}
  next.stack.common.database ||= {}
  form.value = next
  const environments = sanitizeCommonEnvironmentDrafts(readCommonEnvironmentProfiles(next))
  const selectedEnvironment = next.stack.common.selected_environment || environments[0]?.key || ''
  commonConfig.environments = environments
  Object.assign(commonConfig, {
    selectedEnvironment
  })
  loadSelectedCommonEnvironmentDraft(selectedEnvironment)
}

async function loadData() {
  try {
    loading.value = true
    const [monitoringPayload, settingsPayload] = await Promise.all([
      apiGet('/api/web/monitoring'),
      apiGet('/api/web/settings')
    ])
    normalizeState(monitoringPayload)
    namespaceOptions.value = normalizeOptionValues(settingsPayload.NamespaceOptions)
    try {
      stackStatus.value = await apiGet('/api/web/monitoring/status')
    } catch {
      stackStatus.value = null
    }
  } catch (error) {
    ElMessage.error(error.message || '加载应用商店失败')
  } finally {
    loading.value = false
  }
}

function isMonitoringInstalled(item) {
  return Boolean(form.value?.stack?.modules?.[item.key])
}

function hasSavedApplication(key) {
  return Boolean(form.value?.stack?.applications?.[key]) && !Boolean(catalog.value?.[key])
}

function resolveMonitoringComponentSpec(key, config = form.value) {
  return clone(config?.stack?.monitoring_components?.[key] || {})
}

function monitoringComponentValue(spec, key, fallback = '') {
  const values = spec?.values || {}
  if (values[key] != null && String(values[key]).trim() !== '') {
    return values[key]
  }
  const parameter = (spec?.parameters || []).find((item) => String(item?.key || '').trim() === String(key || '').trim())
  if (parameter && parameter.default != null && String(parameter.default).trim() !== '') {
    return parameter.default
  }
  return fallback
}

function ensureMonitoringComponentSpecForSave(item, config = form.value) {
  const spec = resolveMonitoringComponentSpec(item?.key, config)
  if (!spec.key) spec.key = item?.key || ''
  if (!spec.name) spec.name = item?.label || item?.key || ''
  if (!spec.category) spec.category = item?.category || '监控组件'
  if (!spec.description) spec.description = item?.description || ''
  spec.built_in = true
  spec.enabled = Boolean(config?.stack?.modules?.[item?.key])
  spec.parameters ||= []
  spec.values ||= {}
  return spec
}

function resolveApplicationSpec(key, config = form.value) {
  const saved = config?.stack?.applications?.[key]
  const base = catalog.value[key]
  if (base) {
    return mergeApplicationSpec(base, saved, config)
  }
  return saved ? mergeApplicationSpec(saved, saved, config) : null
}

function resolveSharedApplicationValues(applicationKey, config = form.value) {
  const environment = resolveConfiguredCommonEnvironment(config?.stack?.common)
  const database = environment?.database || {}
  const values = {}
  if (environment?.namespace) values.namespace = environment.namespace
  if (environment?.service_type) values.service_type = environment.service_type
  if (environment?.storage_class) values.storage_class = environment.storage_class
  if (environment?.control_plane_url) values.control_plane_url = environment.control_plane_url
  if (environment?.image_registry) values.image_registry = environment.image_registry
  if (environment?.image_pull_secret) values.image_pull_secret = environment.image_pull_secret
  const spec = catalog.value[applicationKey] || config?.stack?.applications?.[applicationKey]
  ;(spec?.parameters || []).forEach((item) => {
    const key = String(item?.key || '').trim()
    if (!key || (key !== 'image' && !key.endsWith('_image'))) {
      return
    }
    const current = config?.stack?.applications?.[applicationKey]?.values?.[key] || spec?.values?.[key] || item?.default || ''
    const resolved = resolveRegistryImage(environment?.image_registry, current)
    if (resolved) {
      values[key] = resolved
    }
  })
  if (database.host) values.db_host = database.host
  if (database.port) values.db_port = database.port
  if (database.user) values.db_user = database.user
  if (database.password) values.db_password = database.password
  if (applicationKey === 'nacos' && database.nacos_db_name) {
    values.db_name = database.nacos_db_name
  }
  if (applicationKey === 'xxljob' && database.xxljob_db_name) {
    values.db_name = database.xxljob_db_name
  }
  if (applicationKey === 'apollo') {
    if (database.apollo_config_db_name) values.config_db_name = database.apollo_config_db_name
    if (database.apollo_portal_db_name) values.portal_db_name = database.apollo_portal_db_name
  }
  if (applicationKey === 'zkui' || applicationKey === 'storm') {
    const namespace = environment?.namespace || config?.stack?.namespace || 'default'
    values.zookeeper_address = [0, 1, 2]
      .map((index) => `zookeeper-${index}.zookeeper-headless.${namespace}.svc.cluster.local:2181`)
      .join(',')
  }
  return values
}

function mergeApplicationSpec(base, override, config = form.value) {
  const merged = clone(base || {})
  if (override) {
    Object.assign(merged, clone(override))
  }
  merged.key = override?.key || base?.key || ''
  merged.name = override?.name || base?.name || merged.key
  merged.category = override?.category || base?.category || '自定义应用'
  merged.description = override?.description || base?.description || ''
  merged.built_in = override?.built_in ?? base?.built_in ?? false
  merged.enabled = Boolean(override?.enabled ?? base?.enabled)
  merged.manifest = shouldUseCatalogManifest(merged.key, override?.manifest)
    ? (base?.manifest || '')
    : (override?.manifest || base?.manifest || '')
  merged.dependencies = Array.from(new Set([...(base?.dependencies || []), ...(override?.dependencies || [])].filter(Boolean)))
  merged.parameters = mergeApplicationParameters(merged.key, base?.parameters || [], override?.parameters || [])
  merged.shared_defaults = resolveSharedApplicationValues(merged.key, config)
  merged.values = { ...(base?.values || {}), ...(merged.shared_defaults || {}), ...(override?.values || {}) }
  return merged
}

function compactApplicationSpec(spec) {
  const next = clone(spec || {})
  const sharedDefaults = next.shared_defaults || {}
  const parameterDefaults = Object.fromEntries((next.parameters || []).map((item) => [item.key, String(item.default ?? '').trim()]))
  const values = {}
  Object.entries(next.values || {}).forEach(([key, value]) => {
    const currentValue = String(value ?? '').trim()
    if (!currentValue) {
      return
    }
    const sharedValue = String(sharedDefaults[key] ?? '').trim()
    const parameterDefault = String(parameterDefaults[key] ?? '').trim()
    if (currentValue !== sharedValue && currentValue !== parameterDefault) {
      values[key] = currentValue
    }
  })
  next.values = values
  delete next.shared_defaults
  return next
}

function mergeApplicationParameters(applicationKey, baseParameters, overrideParameters) {
  const merged = []
  const seen = new Map()
  const allowed = new Set()

  baseParameters.forEach((item) => {
    if (!item?.key) return
    allowed.add(item.key)
    seen.set(item.key, clone(item))
  })
  overrideParameters.forEach((item) => {
    if (!item?.key) return
    if (!allowed.has(item.key)) {
      if (shouldDropLegacyBuiltinParameter(applicationKey, item.key)) return
      return
    }
    if (seen.has(item.key)) {
      seen.set(item.key, { ...seen.get(item.key), ...clone(item) })
      return
    }
    seen.set(item.key, clone(item))
  })

  baseParameters.forEach((item) => {
    if (item?.key && seen.has(item.key)) {
      merged.push(seen.get(item.key))
      seen.delete(item.key)
    }
  })
  overrideParameters.forEach((item) => {
    if (item?.key && seen.has(item.key)) {
      merged.push(seen.get(item.key))
      seen.delete(item.key)
    }
  })
  return merged
}

function shouldDropLegacyBuiltinParameter(applicationKey, key) {
  if (applicationKey !== 'apollo') {
    return false
  }
  return ['image', 'config_db', 'portal_db', 'db_password_secret', 'config_db_url', 'portal_db_url'].includes(String(key || '').trim())
}

function shouldUseCatalogManifest(key, overrideManifest) {
  const raw = String(overrideManifest || '')
  if (!raw.trim()) {
    return true
  }
  if (key === 'apollo') {
    return raw.includes('{{APP_PARAM:config_db_url}}')
      || raw.includes('{{APP_PARAM:portal_db_url}}')
      || raw.includes('apolloconfig/apollo-adminservice:2.3.0')
      || raw.includes('apolloconfig/apollo-configservice:2.3.0')
      || raw.includes('apolloconfig/apollo-portal:2.3.0')
  }
  if (key === 'nacos') {
    return (raw.includes('{{APP_PARAM:nacos_servers}}')
      || raw.includes('MYSQL_SERVICE_HOST')
      || raw.includes('MYSQL_SERVICE_PASSWORD'))
      && !raw.includes('configMapKeyRef')
  }
  if (key === 'rabbitmq') {
    return !raw.includes('rabbitmq-headless') || !raw.includes('15692')
  }
  if (key === 'redis') {
    return !raw.includes('redis-headless')
  }
  if (key === 'zookeeper') {
    return !raw.includes('zookeeper-headless') || !raw.includes('/start-zookeeper')
  }
  if (key === 'nginx') {
    return !raw.includes('{{APP_PARAM:config_default_conf}}')
  }
  if (key === 'storm') {
    return !raw.includes('storm-nimbus-headless') || !raw.includes('storm-config')
  }
  if (key === 'xxljob') {
    return raw.includes('name: PARAMS')
  }
  return false
}

function countEnabledApplications(config) {
  if (!config?.stack?.applications) {
    return 0
  }
  return Object.values(config.stack.applications).filter((item) => item?.enabled).length
}

function dependencyText(dependencies = []) {
  if (!dependencies || !dependencies.length) {
    return '无'
  }
  return dependencies.map((key) => resolveApplicationSpec(key)?.name || key).join('、')
}

function monitoringState(item) {
  const group = monitoringGroupDefinitions.find((candidate) => candidate.key === operatingGroupKey.value)
  if (bulkInstalling.value || operatingKey.value === item.key || group?.applications.includes(item.key)) {
    return { text: '处理中', type: 'warning' }
  }
  if (!isMonitoringInstalled(item)) {
    return { text: '未安装', type: 'info' }
  }
  const pods = (stackStatus.value?.pods || []).filter((pod) => pod.component === item.component)
  if (!pods.length) {
    return { text: '配置已生效', type: 'warning' }
  }
  if (pods.every((pod) => pod.ready)) {
    return { text: '运行中', type: 'success' }
  }
  return { text: '待就绪', type: 'warning' }
}

function applicationState(item) {
  if (operatingKey.value === item.key) {
    return { text: '处理中', type: 'warning' }
  }
  if (item.built_in) {
    return { text: '目录模板', type: 'info' }
  }
  if (item.enabled) {
    return { text: '已启用', type: 'success' }
  }
  if (hasSavedApplication(item.key)) {
    return { text: '已保存', type: 'warning' }
  }
  return { text: '目录模板', type: 'info' }
}

async function preflight() {
  if (!form.value) {
    return
  }
  try {
    checking.value = true
    preflightResult.value = await apiPost('/api/web/monitoring/preflight', { namespace: form.value.stack.namespace })
    storageClasses.value = preflightResult.value.storage_classes || []
    namespaceOptions.value = Array.from(new Set([...namespaceOptions.value, ...(preflightResult.value.namespaces || [])])).sort((left, right) => left.localeCompare(right, 'zh-CN'))
    const denied = (preflightResult.value.permissions || []).filter((item) => !item.allowed)
    if (denied.length) {
      ElMessage.warning(`集群连接成功，但缺少 ${denied.length} 项安装权限`)
    } else {
      ElMessage.success('集群连接和安装权限检查通过')
    }
  } catch (error) {
    ElMessage.error(error.message || '集群环境检查失败')
  } finally {
    checking.value = false
  }
}

function openMonitoringConfig(item) {
  const spec = resolveMonitoringComponentSpec(item.key)
  activeMonitoringApp.value = item
  Object.assign(appConfig, {
    namespace: form.value.stack.namespace,
    controlPlaneURL: form.value.stack.control_plane_url,
    imageRegistry: form.value.stack.image_registry,
    imagePullSecret: form.value.stack.image_pull_secret,
    storageClass: form.value.stack.storage_class,
    serviceType: form.value.stack.service_type,
    image: monitoringComponentValue(spec, 'image', form.value.stack.images[item.key] || ''),
    storageSize: item.storageKey ? monitoringComponentValue(spec, 'storage_size', form.value.stack.storage[item.storageKey] || '') : '',
    resources: item.resourceKey ? {
      request_cpu: monitoringComponentValue(spec, 'request_cpu', form.value.stack.resources?.[item.resourceKey]?.request_cpu || ''),
      request_memory: monitoringComponentValue(spec, 'request_memory', form.value.stack.resources?.[item.resourceKey]?.request_memory || ''),
      limit_cpu: monitoringComponentValue(spec, 'limit_cpu', form.value.stack.resources?.[item.resourceKey]?.limit_cpu || ''),
      limit_memory: monitoringComponentValue(spec, 'limit_memory', form.value.stack.resources?.[item.resourceKey]?.limit_memory || '')
    } : emptyResources(),
    redisAddress: monitoringComponentValue(spec, 'address', form.value.stack.redis_exporter?.address || ''),
    redisPasswordSecretName: monitoringComponentValue(spec, 'password_secret_name', form.value.stack.redis_exporter?.password_secret_name || ''),
    redisPasswordSecretKey: monitoringComponentValue(spec, 'password_secret_key', form.value.stack.redis_exporter?.password_secret_key || ''),
    redisSkipLatencyHistogram: String(monitoringComponentValue(spec, 'skip_latency_histogram', String(form.value.stack.redis_exporter?.skip_latency_histogram ?? true))).toLowerCase() === 'true'
  })
  configVisible.value = true
}

async function saveMonitoringConfig() {
  if (!activeMonitoringApp.value || !form.value) {
    return
  }
  try {
    configSaving.value = true
    const next = clone(form.value)
    next.stack.monitoring_components ||= {}
    next.stack.namespace = appConfig.namespace
    next.stack.control_plane_url = appConfig.controlPlaneURL
    next.stack.image_registry = appConfig.imageRegistry
    next.stack.image_pull_secret = appConfig.imagePullSecret
    next.stack.storage_class = appConfig.storageClass
    next.stack.service_type = appConfig.serviceType
    next.stack.images[activeMonitoringApp.value.key] = appConfig.image
    const spec = resolveMonitoringComponentSpec(activeMonitoringApp.value.key, next)
    spec.values ||= {}
    spec.values.image = appConfig.image
    if (activeMonitoringApp.value.storageKey) {
      next.stack.storage[activeMonitoringApp.value.storageKey] = appConfig.storageSize
      spec.values.storage_size = appConfig.storageSize
    }
    if (activeMonitoringApp.value.resourceKey) {
      next.stack.resources[activeMonitoringApp.value.resourceKey] = clone(appConfig.resources)
      spec.values.request_cpu = appConfig.resources.request_cpu || ''
      spec.values.request_memory = appConfig.resources.request_memory || ''
      spec.values.limit_cpu = appConfig.resources.limit_cpu || ''
      spec.values.limit_memory = appConfig.resources.limit_memory || ''
    }
    if (activeMonitoringApp.value.key === 'redis_exporter') {
      next.stack.redis_exporter = {
        address: appConfig.redisAddress,
        password_secret_name: appConfig.redisPasswordSecretName,
        password_secret_key: appConfig.redisPasswordSecretKey,
        skip_latency_histogram: appConfig.redisSkipLatencyHistogram
      }
      spec.values.address = appConfig.redisAddress
      spec.values.password_secret_name = appConfig.redisPasswordSecretName
      spec.values.password_secret_key = appConfig.redisPasswordSecretKey
      spec.values.skip_latency_histogram = String(Boolean(appConfig.redisSkipLatencyHistogram))
    }
    next.stack.monitoring_components[activeMonitoringApp.value.key] = spec

    await apiPost('/api/web/monitoring/apply', {
      config: next,
      change_summary: `更新 ${activeMonitoringApp.value.label} 安装配置`
    })
    configVisible.value = false
    ElMessage.success('监控组件配置已保存')
    await loadData()
  } catch (error) {
    ElMessage.error(error.message || '保存监控组件配置失败')
  } finally {
    configSaving.value = false
  }
}

async function openMonitoringManifest(item) {
  activeManifestApp.value = item
  manifestVisible.value = true
  manifestEditor.value = ''
  await loadMonitoringManifest(false)
}

async function loadMonitoringManifest(generated) {
  if (!activeManifestApp.value || !form.value) {
    return
  }
  try {
    manifestLoading.value = true
    const payload = await apiPost('/api/web/monitoring/application-manifest', {
      config: form.value,
      application: activeManifestApp.value.key,
      generated
    })
    manifestEditor.value = payload.yaml || ''
    manifestUsesGenerated.value = payload.source === 'generated'
  } catch (error) {
    ElMessage.error(error.message || '加载安装清单失败')
  } finally {
    manifestLoading.value = false
  }
}

function usesStackManifestStore(key) {
  const normalizedKey = String(key || '').trim()
  return monitoringItems.some((item) => item.key === normalizedKey)
}

function monitoringManifestConfig() {
  const next = clone(form.value)
  const key = String(activeManifestApp.value?.key || '').trim()
  if (!key) {
    return next
  }
  if (usesStackManifestStore(key)) {
    next.stack.monitoring_components ||= {}
    next.stack.manifests ||= {}
    const spec = resolveMonitoringComponentSpec(key, next)
    spec.manifest = manifestUsesGenerated.value ? '' : normalizeManifest(manifestEditor.value)
    next.stack.monitoring_components[key] = spec
    delete next.stack.manifests[key]
    return next
  }
  next.stack.manifests ||= {}
  delete next.stack.manifests[key]
  next.stack.applications ||= {}
  const spec = resolveApplicationSpec(key, next)
  if (!spec) {
    return next
  }
  spec.manifest = normalizeManifest(manifestEditor.value)
  next.stack.applications[key] = compactApplicationSpec(spec)
  return next
}

function isMonitoringManifestCustomized(item) {
  return Boolean(form.value?.stack?.monitoring_components?.[item.key]?.manifest?.trim())
}

function isApplicationManifestCustomized(item) {
  return Boolean(form.value?.stack?.applications?.[item.key]?.manifest?.trim())
}

async function openStandardManifest(item) {
  activeManifestApp.value = item
  manifestVisible.value = true
  manifestEditor.value = ''
  await loadMonitoringManifest(false)
}

async function restoreMonitoringManifest() {
  if (usesStackManifestStore(activeManifestApp.value?.key)) {
    await loadMonitoringManifest(true)
    return
  }
  await loadMonitoringManifest(false)
}

async function validateMonitoringManifest() {
  if (!activeManifestApp.value) {
    return
  }
  try {
    manifestValidating.value = true
    await apiPost('/api/web/monitoring/preview', monitoringManifestConfig())
    ElMessage.success('安装清单校验通过')
  } catch (error) {
    ElMessage.error(error.message || '安装清单校验失败')
  } finally {
    manifestValidating.value = false
  }
}

async function saveMonitoringManifest() {
  if (!activeManifestApp.value) {
    return
  }
  try {
    manifestSaving.value = true
    await apiPost('/api/web/monitoring/apply', {
      config: monitoringManifestConfig(),
      change_summary: `${manifestUsesGenerated.value ? '恢复' : '更新'} ${activeManifestTitle.value} 安装清单`
    })
    manifestVisible.value = false
    ElMessage.success('安装清单已保存')
    await loadData()
  } catch (error) {
    ElMessage.error(error.message || '保存安装清单失败')
  } finally {
    manifestSaving.value = false
  }
}

function openInstallAllMonitoringDialog() {
  openMonitoringActionDialog(monitoringItems, '监控套件', 'all', 'install')
}

function installMonitoringGroup(group) {
  openMonitoringActionDialog(group.items, group.label, group.key, 'install')
}

function openMonitoringActionDialog(items, label, busyKey, mode) {
  syncSelectedCommonEnvironmentDraft()
  installTarget.item = null
  installTarget.items = items || []
  installTarget.label = label || '监控组件'
  installTarget.mode = mode
  installTarget.subject = 'monitoring'
  installTarget.busyKey = busyKey || ''
  installTarget.isApplication = false
  installTarget.environment = commonConfig.selectedEnvironment || commonConfig.environments[0]?.key || ''
  installDialogVisible.value = true
}

async function executeMonitoringCollection(items, label, busyKey, environmentKey, mode) {
  const action = mode === 'uninstall' ? '卸载' : '安装/更新'
  let succeeded = false
  try {
    if (busyKey === 'all') {
      bulkInstalling.value = mode !== 'uninstall'
    } else {
      operatingGroupKey.value = busyKey
    }
    const next = clone(form.value)
    applyCommonConfigToPayload(next)
    const environment = applyCommonEnvironmentToPayload(next, environmentKey)
    if (!environment) {
      ElMessage.warning('请先选择可用的部署环境')
      return
    }
    next.stack.namespace = environment.namespace || next.stack.namespace
    if (mode !== 'uninstall' && !enabledDeploymentCount(next)) {
      Object.keys(next.stack.modules).forEach((key) => {
        next.stack.modules[key] = false
      })
    }
    if (mode === 'uninstall') {
      const payload = await apiPost('/api/web/monitoring/uninstall', {
        config: next,
        selection: { modules: (items || []).map((item) => item.key) },
        purge_data: false
      })
      ElMessage.success(payload.message || `${label}${action}完成`)
    } else {
      items.forEach((item) => enableMonitoringModule(next, item))
      const payload = await apiPost('/api/web/monitoring/install', {
        config: next,
        selection: { modules: collectMonitoringModuleKeys(items) },
        change_summary: `${action}${label}（环境 ${environment.name || environment.key} / 命名空间 ${next.stack.namespace}）`
      })
      ElMessage.success(payload.message || `${label}${action}完成`)
    }
    succeeded = true
    await loadData()
  } catch (error) {
    ElMessage.error(error.message || `${label}${action}失败`)
  } finally {
    bulkInstalling.value = false
    operatingGroupKey.value = ''
  }
  return succeeded
}

async function installMonitoringItem(item) {
  openMonitoringActionDialog([item], item.label, item.key, 'install')
}

function enableMonitoringModule(config, item) {
  item.dependencies.forEach((dependencyKey) => {
    const dependency = monitoringItems.find((candidate) => candidate.key === dependencyKey)
    if (dependency) {
      enableMonitoringModule(config, dependency)
    }
  })
  config.stack.modules[item.key] = true
}

function enabledDeploymentCount(config) {
  return monitoringItems.filter((item) => config?.stack?.modules?.[item.key]).length + countEnabledApplications(config)
}

function collectMonitoringModuleKeys(items) {
  const selected = new Set()
  const visit = (key) => {
    const normalizedKey = String(key || '').trim()
    if (!normalizedKey || selected.has(normalizedKey)) {
      return
    }
    const dependency = monitoringItems.find((candidate) => candidate.key === normalizedKey)
    ;(dependency?.dependencies || []).forEach(visit)
    selected.add(normalizedKey)
  }
  ;(items || []).forEach((item) => visit(item?.key))
  return Array.from(selected)
}

function collectApplicationInstallKeys(key, config = form.value, seen = new Set()) {
  const normalizedKey = String(key || '').trim()
  if (!normalizedKey || seen.has(normalizedKey)) {
    return Array.from(seen)
  }
  const spec = resolveApplicationSpec(normalizedKey, config)
  if (!spec) {
    return Array.from(seen)
  }
  ;(spec.dependencies || []).forEach((dependencyKey) => collectApplicationInstallKeys(dependencyKey, config, seen))
  seen.add(normalizedKey)
  return Array.from(seen)
}

function openStandardEditor(key) {
  const spec = resolveApplicationSpec(key)
  if (!spec) {
    return
  }
  applicationEditor.value = toApplicationEditor(spec, {
    builtIn: true,
    isNew: false,
    originalKey: key,
    sharedDefaults: spec.shared_defaults || {}
  })
  applicationEditorVisible.value = true
}

function openCustomEditor(key = '') {
  if (key) {
    const spec = resolveApplicationSpec(key)
    if (!spec) {
      return
    }
    applicationEditor.value = toApplicationEditor(spec, {
      builtIn: false,
      isNew: false,
      originalKey: key,
      sharedDefaults: spec.shared_defaults || {}
    })
  } else {
    applicationEditor.value = {
      originalKey: '',
      builtIn: false,
      isNew: true,
      key: '',
      name: '',
      category: '自定义应用',
      description: '',
      enabled: false,
      dependenciesText: '',
      manifest: '',
      parameters: [],
      sharedDefaults: {}
    }
  }
  applicationEditorVisible.value = true
}

function toApplicationEditor(spec, meta) {
  const parameters = (spec.parameters || []).map((item) => ({
    key: item.key || '',
    label: item.label || '',
    type: item.type || 'text',
    description: item.description || '',
    default: item.default || '',
    required: Boolean(item.required),
    value: spec.values?.[item.key] ?? item.default ?? ''
  }))
  return {
    originalKey: meta.originalKey || spec.key || '',
    builtIn: Boolean(meta.builtIn),
    isNew: Boolean(meta.isNew),
    key: spec.key || '',
    name: spec.name || '',
    category: spec.category || '自定义应用',
    description: spec.description || '',
    enabled: Boolean(spec.enabled),
    dependenciesText: (spec.dependencies || []).join('\n'),
    manifest: spec.manifest || '',
    parameters,
    sharedDefaults: clone(meta.sharedDefaults || {})
  }
}

function addParameterRow() {
  if (!applicationEditor.value) {
    return
  }
  applicationEditor.value.parameters.push({
    key: '',
    label: '',
    type: 'text',
    description: '',
    default: '',
    required: false,
    value: ''
  })
}

function removeParameterRow(index) {
  if (!applicationEditor.value) {
    return
  }
  applicationEditor.value.parameters.splice(index, 1)
}

function buildApplicationSpecFromEditor(forceEnabled = false) {
  const source = clone(applicationEditor.value)
  const parameters = []
  const values = {}

  source.parameters.forEach((item) => {
    const key = normalizeKey(item.key)
    if (!key) {
      return
    }
    const parameter = {
      key,
      label: (item.label || key).trim(),
      type: (item.type || 'text').trim(),
      description: (item.description || '').trim(),
      default: (item.default || '').trim(),
      required: Boolean(item.required)
    }
    parameters.push(parameter)
    const currentValue = item.value == null ? '' : String(item.value).trim()
    const sharedValue = String(source.sharedDefaults?.[key] || '').trim()
    const parameterDefault = String(item.default || '').trim()
    if (currentValue !== '' && currentValue !== sharedValue && currentValue !== parameterDefault) {
      values[key] = currentValue
    }
  })

  return {
    key: normalizeKey(source.key),
    name: (source.name || '').trim(),
    category: (source.category || '').trim(),
    description: (source.description || '').trim(),
    built_in: Boolean(source.builtIn),
    enabled: forceEnabled ? true : Boolean(source.enabled),
    manifest: normalizeManifest(source.manifest),
    parameters,
    values,
    dependencies: parseMultilineList(source.dependenciesText)
  }
}

function normalizeKey(value) {
  return String(value || '')
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9_-]+/g, '-')
    .replace(/-+/g, '-')
    .replace(/^-|-$/g, '')
}

function normalizeManifest(value) {
  const trimmed = String(value || '').trim()
  return trimmed ? `${trimmed}\n` : ''
}

function parseMultilineList(value) {
  return String(value || '')
    .split(/[\n,;]+/)
    .map((item) => item.trim())
    .filter(Boolean)
}

async function parameterizeEditorYAML() {
  if (!applicationEditor.value?.manifest?.trim()) {
    ElMessage.warning('请先粘贴或上传一份 YAML')
    return
  }
  try {
    parameterizing.value = true
    const payload = await apiPost('/api/web/monitoring/application/parameterize', {
      yaml: applicationEditor.value.manifest
    })
    applicationEditor.value.manifest = payload.manifest || applicationEditor.value.manifest
    applicationEditor.value.parameters = (payload.parameters || []).map((item) => ({
      key: item.key || '',
      label: item.label || '',
      type: item.type || 'text',
      description: item.description || '',
      default: item.default || '',
      required: Boolean(item.required),
      value: payload.values?.[item.key] ?? item.default ?? ''
    }))
    ElMessage.success('已识别常改字段，可以直接在配置面板里维护这些参数')
  } catch (error) {
    ElMessage.error(error.message || '自动识别参数失败')
  } finally {
    parameterizing.value = false
  }
}

async function validateApplicationEditor() {
  if (!applicationEditor.value || !form.value) {
    return
  }
  try {
    appValidating.value = true
    const draft = buildApplicationSpecFromEditor(true)
    const next = clone(form.value)
    if (applicationEditor.value.originalKey && applicationEditor.value.originalKey !== draft.key) {
      delete next.stack.applications[applicationEditor.value.originalKey]
    }
    next.stack.applications[draft.key] = draft
    await apiPost('/api/web/monitoring/preview', next)
    ElMessage.success('应用清单校验通过')
  } catch (error) {
    ElMessage.error(error.message || '应用清单校验失败')
  } finally {
    appValidating.value = false
  }
}

async function saveApplicationEditor() {
  if (!applicationEditor.value || !form.value) {
    return
  }
  try {
    appSaving.value = true
    const draft = buildApplicationSpecFromEditor(false)
    if (!draft.key) {
      ElMessage.warning('应用标识不能为空')
      return
    }
    if (!draft.name) {
      ElMessage.warning('应用名称不能为空')
      return
    }
    const next = clone(form.value)
    if (applicationEditor.value.originalKey && applicationEditor.value.originalKey !== draft.key) {
      delete next.stack.applications[applicationEditor.value.originalKey]
    }
    next.stack.applications[draft.key] = draft
    await apiPost('/api/web/monitoring/apply', {
      config: next,
      change_summary: applicationEditor.value.isNew ? `新增应用目录项 ${draft.name}` : `更新应用目录项 ${draft.name}`
    })
    applicationEditorVisible.value = false
    ElMessage.success('应用目录已保存')
    await loadData()
  } catch (error) {
    ElMessage.error(error.message || '保存应用目录失败')
  } finally {
    appSaving.value = false
  }
}

async function saveCommonConfig() {
  if (!form.value) {
    return
  }
  try {
    commonSaving.value = true
    const next = clone(form.value)
    applyCommonConfigToPayload(next)
    await apiPost('/api/web/monitoring/apply', {
      config: next,
      change_summary: '更新公共配置'
    })
    ElMessage.success('公共配置已保存')
    await loadData()
  } catch (error) {
    ElMessage.error(error.message || '保存公共配置失败')
  } finally {
    commonSaving.value = false
  }
}

function openInstallDialog(item) {
  syncSelectedCommonEnvironmentDraft()
  installTarget.item = item
  installTarget.items = []
  installTarget.label = item?.name || item?.key || ''
  installTarget.mode = 'install'
  installTarget.subject = 'application'
  installTarget.busyKey = item?.key || ''
  installTarget.isApplication = true
  installTarget.environment = commonConfig.selectedEnvironment || commonConfig.environments[0]?.key || ''
  installDialogVisible.value = true
}

function openUninstallDialog(item, isApplication) {
  syncSelectedCommonEnvironmentDraft()
  installTarget.item = item
  installTarget.items = isApplication ? [] : [item]
  installTarget.label = isApplication ? (item?.name || item?.key || '') : (item?.label || item?.key || '')
  installTarget.mode = 'uninstall'
  installTarget.subject = isApplication ? 'application' : 'monitoring'
  installTarget.busyKey = item?.key || ''
  installTarget.isApplication = isApplication
  installTarget.environment = commonConfig.selectedEnvironment || commonConfig.environments[0]?.key || ''
  installDialogVisible.value = true
}

async function confirmEnvironmentAction() {
  if (installTarget.subject === 'monitoring') {
    const succeeded = await executeMonitoringCollection(
      installTarget.items, installTarget.label, installTarget.busyKey, installTarget.environment, installTarget.mode
    )
    if (succeeded) {
      installDialogVisible.value = false
    }
    return
  }
  if (installTarget.mode === 'uninstall') {
    await confirmUninstallApplication()
    return
  }
  await confirmInstallApplication()
}

async function confirmInstallApplication() {
  if (!form.value || !installTarget.item) {
    return
  }
  const item = installTarget.item
  const action = item.built_in ? '安装/更新' : item.enabled ? '更新' : '安装'
  try {
    installSubmitting.value = true
    operatingKey.value = item.key
    const next = clone(form.value)
    applyCommonConfigToPayload(next)
    const environment = applyCommonEnvironmentToPayload(next, installTarget.environment)
    if (!environment) {
      ElMessage.warning('请先选择可用的部署环境')
      return
    }
    next.stack.namespace = environment.namespace || next.stack.namespace
    if (!next.stack.namespace) {
      ElMessage.warning(`环境 ${environment.name || environment.key} 还没有配置命名空间`)
      return
    }
    enableApplicationSpec(next, item.key)
    const payload = await apiPost('/api/web/monitoring/install', {
      config: next,
      selection: { applications: collectApplicationInstallKeys(item.key, next) },
      change_summary: `${action}应用 ${item.name}（环境 ${environment.name || environment.key} / 命名空间 ${next.stack.namespace}）`
    })
    installDialogVisible.value = false
    ElMessage.success(payload.message || `${item.name}${action}完成`)
    await loadData()
  } catch (error) {
    ElMessage.error(error.message || `${item.name}${action}失败`)
  } finally {
    installSubmitting.value = false
    operatingKey.value = ''
  }
}

async function confirmUninstallApplication() {
  if (!form.value || !installTarget.item) {
    return
  }
  const item = installTarget.item
  try {
    installSubmitting.value = true
    operatingKey.value = item.key
    const next = clone(form.value)
    applyCommonConfigToPayload(next)
    const environment = applyCommonEnvironmentToPayload(next, installTarget.environment)
    if (!environment) {
      ElMessage.warning('请先选择可用的部署环境')
      return
    }
    next.stack.namespace = environment.namespace || next.stack.namespace
    if (!next.stack.namespace) {
      ElMessage.warning(`环境 ${environment.name || environment.key} 还没有配置命名空间`)
      return
    }
    const payload = await apiPost('/api/web/monitoring/uninstall', {
      config: next,
      selection: { applications: [item.key] },
      purge_data: false
    })
    installDialogVisible.value = false
    ElMessage.success(payload.message || `${item.name}卸载完成`)
    await loadData()
  } catch (error) {
    ElMessage.error(error.message || `${item.name}卸载失败`)
  } finally {
    installSubmitting.value = false
    operatingKey.value = ''
  }
}

function enableApplicationSpec(config, key, seen = new Set()) {
  if (seen.has(key)) {
    return
  }
  seen.add(key)
  const spec = resolveApplicationSpec(key, config)
  if (!spec) {
    return
  }
  ;(spec.dependencies || []).forEach((dependencyKey) => enableApplicationSpec(config, dependencyKey, seen))
  spec.enabled = true
  config.stack.applications[key] = compactApplicationSpec(spec)
}

async function uninstallResource(item, isApplication) {
  openUninstallDialog(item, isApplication)
}

async function uninstallResourceLegacy(item, isApplication) {
  if (!form.value) {
    return
  }
  try {
    await ElMessageBox.confirm(`将卸载 ${isApplication ? item.name : item.label}，默认保留持久化数据，是否继续？`, '卸载确认', {
      type: 'warning',
      confirmButtonText: '确认卸载'
    })
    operatingKey.value = item.key
    const next = clone(form.value)
    if (isApplication) {
      const spec = resolveApplicationSpec(item.key, next)
      if (spec) {
        spec.enabled = false
        next.stack.applications[item.key] = compactApplicationSpec(spec)
      }
    } else {
      next.stack.modules[item.key] = false
    }

    if (enabledDeploymentCount(next) > 0) {
      await apiPost('/api/web/monitoring/install', {
        config: next,
        change_summary: `卸载应用 ${isApplication ? item.name : item.label}`
      })
    } else {
      await apiPost('/api/web/monitoring/uninstall', { purge_data: false })
      await apiPost('/api/web/monitoring/apply', {
        config: next,
        change_summary: `卸载最后一个应用 ${isApplication ? item.name : item.label}`
      })
    }
    ElMessage.success(`${isApplication ? item.name : item.label} 已卸载`)
    await loadData()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error(error.message || `${isApplication ? item.name : item.label} 卸载失败`)
    }
  } finally {
    operatingKey.value = ''
  }
}

async function deleteCustomApplication(item) {
  if (!form.value) {
    return
  }
  try {
    await ElMessageBox.confirm(`将删除应用目录项“${item.name}”。如果它已启用，会先从当前部署中移除。是否继续？`, '删除确认', {
      type: 'warning',
      confirmButtonText: '确认删除'
    })
    deletingApp.value = true
    const next = clone(form.value)
    delete next.stack.applications[item.key]
    if (item.enabled) {
      if (enabledDeploymentCount(next) > 0) {
        await apiPost('/api/web/monitoring/install', {
          config: next,
          change_summary: `删除应用 ${item.name}`
        })
      } else {
        await apiPost('/api/web/monitoring/uninstall', { purge_data: false })
        await apiPost('/api/web/monitoring/apply', {
          config: next,
          change_summary: `删除最后一个应用 ${item.name}`
        })
      }
    } else {
      await apiPost('/api/web/monitoring/apply', {
        config: next,
        change_summary: `删除应用目录项 ${item.name}`
      })
    }
    ElMessage.success('应用目录项已删除')
    await loadData()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error(error.message || '删除应用目录项失败')
    }
  } finally {
    deletingApp.value = false
  }
}

async function deleteCurrentEditorApplication() {
  if (!applicationEditor.value) {
    return
  }
  const spec = resolveApplicationSpec(applicationEditor.value.originalKey)
  if (spec) {
    await deleteCustomApplication(spec)
    applicationEditorVisible.value = false
  }
}

function triggerYAMLUpload() {
  yamlUploadInput.value?.click()
}

function triggerDirectoryUpload() {
  directoryUploadInput.value?.click()
}

async function handleYAMLFileChange(event) {
  const file = event.target?.files?.[0]
  if (!file || !applicationEditor.value) {
    return
  }
  try {
    const text = await file.text()
    applicationEditor.value.manifest = text
    if (applicationEditor.value.isNew && !applicationEditor.value.name) {
      const baseName = file.name.replace(/\.(yaml|yml)$/i, '')
      applicationEditor.value.name = baseName
      applicationEditor.value.key = normalizeKey(baseName)
    }
    ElMessage.success('YAML 已导入，可以继续识别参数或直接保存')
  } catch (error) {
    ElMessage.error(error.message || '读取 YAML 文件失败')
  } finally {
    event.target.value = ''
  }
}

async function handleDirectoryFileChange(event) {
  const files = Array.from(event.target?.files || [])
  event.target.value = ''
  if (!files.length || !form.value) {
    return
  }

  const yamlFiles = files.filter(isYAMLFile)
  if (!yamlFiles.length) {
    ElMessage.warning('所选目录中没有找到 .yaml 或 .yml 文件')
    return
  }

  try {
    importingDirectory.value = true
    const groups = buildImportGroups(yamlFiles)
    const next = clone(form.value)
    next.stack.applications ||= {}
    const importedNames = []

    for (const group of groups) {
      const manifest = await joinImportGroupFiles(group.files)
      const payload = await apiPost('/api/web/monitoring/application/parameterize', { yaml: manifest })
      const spec = buildImportedApplicationSpec(group, payload, next)
      next.stack.applications[spec.key] = spec
      importedNames.push(spec.name || spec.key)
    }

    await apiPost('/api/web/monitoring/apply', {
      config: next,
      change_summary: `批量导入项目目录应用（${importedNames.length}项）`
    })
    ElMessage.success(`已导入 ${importedNames.length} 项应用目录`)
    await loadData()
  } catch (error) {
    ElMessage.error(error.message || '导入项目目录失败')
  } finally {
    importingDirectory.value = false
  }
}

function isYAMLFile(file) {
  return /\.ya?ml$/i.test(file?.name || '')
}

function buildImportGroups(files) {
  const grouped = new Map()
  files.forEach((file) => {
    const relativePath = file.webkitRelativePath || file.name
    const descriptor = describeImportTarget(relativePath)
    const groupKey = descriptor.type === 'standard' ? `standard:${descriptor.key}` : `custom:${descriptor.key}`
    if (!grouped.has(groupKey)) {
      grouped.set(groupKey, { ...descriptor, files: [] })
    }
    grouped.get(groupKey).files.push(file)
  })
  return Array.from(grouped.values()).sort((left, right) => left.key.localeCompare(right.key, 'zh-CN'))
}

function describeImportTarget(relativePath) {
  const normalized = String(relativePath || '').replace(/\\/g, '/')
  const lower = normalized.toLowerCase()
  const standardKey = detectStandardImportKey(lower)
  if (standardKey) {
    const standard = resolveApplicationSpec(standardKey) || catalog.value[standardKey]
    return {
      type: 'standard',
      key: standardKey,
      name: standard?.name || standardKey,
      category: standard?.category || '标准中间件',
      label: normalized
    }
  }

  const parts = normalized.split('/').filter(Boolean)
  const baseName = parts.at(-1)?.replace(/\.ya?ml$/i, '') || 'application'
  const parent = parts.at(-2) || parts.at(-3) || 'imported'
  const stem = normalizeImportStem(baseName)
  const key = normalizeKey(`${parent}-${stem}`) || normalizeKey(stem) || 'imported-app'
  return {
    type: 'custom',
    key,
    name: formatImportedName(stem || baseName),
    category: formatImportedName(parent),
    label: normalized
  }
}

function detectStandardImportKey(lowerPath) {
  const patterns = [
    ['xxljob', ['xxljob', 'xxl-job']],
    ['vsftpd', ['vsftpd']],
    ['rabbitmq', ['rabbitmq']],
    ['zookeeper', ['zookeeper']],
    ['zkui', ['zkui']],
    ['storm', ['storm', 'nimbus', 'supervisor', 'storm-ui']],
    ['apollo', ['apollo']],
    ['nacos', ['nacos']],
    ['redis', ['redis']],
    ['nginx', ['nginx']]
  ]
  for (const [key, tokens] of patterns) {
    if (tokens.some((token) => lowerPath.includes(token))) {
      return key
    }
  }
  return ''
}

function normalizeImportStem(value) {
  return String(value || '')
    .replace(/-(svc|service|cm|configmap|config|pvc|pv|secret|sa|rbac|deploy|deployment)$/i, '')
    .replace(/_(svc|service|cm|configmap|config|pvc|pv|secret|sa|rbac|deploy|deployment)$/i, '')
}

function formatImportedName(value) {
  const normalized = String(value || '').replace(/[-_]+/g, ' ').trim()
  return normalized || '导入应用'
}

async function joinImportGroupFiles(files) {
  const texts = []
  for (const file of files) {
    texts.push((await file.text()).trim())
  }
  return texts.filter(Boolean).join('\n---\n')
}

function buildImportedApplicationSpec(group, payload, config) {
  const imported = {
    key: group.key,
    name: group.name,
    category: group.category || '目录导入',
    description: `从目录导入：${group.label}${group.files?.length > 1 ? `（合并 ${group.files.length} 份 YAML）` : ''}`,
    built_in: group.type === 'standard',
    enabled: false,
    manifest: payload.manifest || '',
    parameters: payload.parameters || [],
    values: payload.values || {},
    dependencies: group.type === 'standard' ? (resolveApplicationSpec(group.key, config)?.dependencies || catalog.value[group.key]?.dependencies || []) : []
  }
  const existing = config?.stack?.applications?.[group.key]
  return mergeApplicationSpec(group.type === 'standard' ? (catalog.value[group.key] || {}) : (existing || {}), existing ? { ...existing, ...imported } : imported)
}

function deploymentOperationText(value) {
  return { deploy: '安装/更新', 'dry-run': '环境预检', uninstall: '卸载' }[value] || value
}

function deploymentStatusText(value) {
  return { success: '成功', failed: '失败', running: '执行中' }[value] || value
}

function formatBeijingTime(value) {
  if (!value) {
    return '-'
  }
  return new Intl.DateTimeFormat('zh-CN', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false
  }).format(new Date(value))
}

onMounted(loadData)
</script>
