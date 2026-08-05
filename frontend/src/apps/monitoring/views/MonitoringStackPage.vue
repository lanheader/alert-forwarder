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
      <el-collapse v-model="preflightSections" class="marketplace-preflight-collapse">
        <el-collapse-item name="cluster">
          <template #title>
            <div class="marketplace-preflight-collapse__title">
              <strong>集群基础检查</strong>
              <el-tag size="small" :type="deniedPermissionCount ? 'danger' : 'success'">
                {{ deniedPermissionCount ? `${deniedPermissionCount} 项缺少权限` : '连接与权限正常' }}
              </el-tag>
            </div>
          </template>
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
        </el-collapse-item>

        <el-collapse-item name="applications">
          <template #title>
            <div class="marketplace-preflight-collapse__title">
              <strong>标准中间件安装预检</strong>
              <el-tag size="small" :type="failedApplicationPreflightCount ? 'danger' : 'success'">
                {{ failedApplicationPreflightCount ? `${failedApplicationPreflightCount} 个应用失败` : `${applicationPreflightChecks.length} 个应用通过` }}
              </el-tag>
            </div>
          </template>
          <div class="marketplace-preflight-table">
            <el-table :data="applicationPreflightChecks" row-key="application" border empty-text="没有可预检的标准中间件">
              <el-table-column type="expand" width="48">
                <template #default="{ row }">
                  <div class="marketplace-preflight-resources">
                    <el-table :data="row.resources || []" size="small" border empty-text="未执行到具体 Kubernetes 资源">
                      <el-table-column prop="kind" label="类型" width="160" />
                      <el-table-column label="资源" min-width="260">
                        <template #default="{ row: resource }">
                          {{ resource.namespace ? `${resource.namespace}/` : '' }}{{ resource.name }}
                        </template>
                      </el-table-column>
                      <el-table-column label="结果" width="110">
                        <template #default="{ row: resource }">
                          <el-tag size="small" :type="resource.success ? 'success' : 'danger'">{{ resource.success ? '通过' : '失败' }}</el-tag>
                        </template>
                      </el-table-column>
                      <el-table-column prop="message" label="说明" min-width="360" show-overflow-tooltip />
                    </el-table>
                  </div>
                </template>
              </el-table-column>
              <el-table-column prop="name" label="应用" min-width="170" />
              <el-table-column prop="category" label="分类" min-width="130" />
              <el-table-column prop="namespace" label="目标命名空间" min-width="170" />
              <el-table-column label="资源进度" width="110">
                <template #default="{ row }">{{ row.checked_resource_count || 0 }}/{{ row.resource_count || 0 }}</template>
              </el-table-column>
              <el-table-column label="结果" width="110">
                <template #default="{ row }">
                  <el-tag :type="row.success ? 'success' : 'danger'">{{ row.success ? '通过' : '失败' }}</el-tag>
                </template>
              </el-table-column>
              <el-table-column label="错误" min-width="360">
                <template #default="{ row }">
                  <span :class="['marketplace-preflight-error', { 'is-empty': !row.error }]">{{ row.error || '-' }}</span>
                </template>
              </el-table-column>
            </el-table>
          </div>
        </el-collapse-item>

        <el-collapse-item name="monitoring">
          <template #title>
            <div class="marketplace-preflight-collapse__title">
              <strong>监控套件安装预检</strong>
              <el-tag size="small" :type="failedMonitoringPreflightCount ? 'danger' : 'success'">
                {{ failedMonitoringPreflightCount ? `${failedMonitoringPreflightCount} 个组件失败` : `${monitoringPreflightChecks.length} 个组件通过` }}
              </el-tag>
            </div>
          </template>
          <div class="marketplace-preflight-table">
            <el-table :data="monitoringPreflightChecks" row-key="application" border empty-text="没有可预检的监控组件">
              <el-table-column type="expand" width="48">
                <template #default="{ row }">
                  <div class="marketplace-preflight-resources">
                    <el-table :data="row.resources || []" size="small" border empty-text="未执行到具体 Kubernetes 资源">
                      <el-table-column prop="kind" label="类型" width="160" />
                      <el-table-column label="资源" min-width="260">
                        <template #default="{ row: resource }">
                          {{ resource.namespace ? `${resource.namespace}/` : '' }}{{ resource.name }}
                        </template>
                      </el-table-column>
                      <el-table-column label="结果" width="110">
                        <template #default="{ row: resource }">
                          <el-tag size="small" :type="resource.success ? 'success' : 'danger'">{{ resource.success ? '通过' : '失败' }}</el-tag>
                        </template>
                      </el-table-column>
                      <el-table-column prop="message" label="说明" min-width="360" show-overflow-tooltip />
                    </el-table>
                  </div>
                </template>
              </el-table-column>
              <el-table-column prop="name" label="组件" min-width="170" />
              <el-table-column prop="category" label="分类" min-width="130" />
              <el-table-column prop="namespace" label="目标命名空间" min-width="170" />
              <el-table-column label="资源进度" width="110">
                <template #default="{ row }">{{ row.checked_resource_count || 0 }}/{{ row.resource_count || 0 }}</template>
              </el-table-column>
              <el-table-column label="结果" width="110">
                <template #default="{ row }">
                  <el-tag :type="row.success ? 'success' : 'danger'">{{ row.success ? '通过' : '失败' }}</el-tag>
                </template>
              </el-table-column>
              <el-table-column label="错误" min-width="360">
                <template #default="{ row }">
                  <span :class="['marketplace-preflight-error', { 'is-empty': !row.error }]">{{ row.error || '-' }}</span>
                </template>
              </el-table-column>
            </el-table>
          </div>
        </el-collapse-item>
      </el-collapse>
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
                  <el-option label="布尔（字符串）" value="bool-string" />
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

    <InstallDialog
      v-model="installDialogVisible"
      v-model:environment="installTarget.environment"
      :title="installDialogTitle"
      :help-text="installDialogHelpText"
      :environment-options="commonEnvironmentOptions"
      :environment-summary="installEnvironmentSummary"
      :submitting="installSubmitting"
      :confirm-text="installDialogConfirmText"
      @confirm="confirmEnvironmentAction"
    />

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
import { useCommonEnvironment } from '../composables/useCommonEnvironment'
import { useApplicationEditor } from '../composables/useApplicationEditor'
import { useApplicationSpec } from '../composables/useApplicationSpec'
import { useInstallActions } from '../composables/useInstallActions'
import { useYAMLImport } from '../composables/useYAMLImport'
import InstallDialog from '../components/InstallDialog.vue'
import {
  clone,
  deploymentOperationText,
  deploymentStatusText,
  detectStandardImportKey,
  emptyResources,
  formatBeijingTime,
  formatImportedName,
  isYAMLFile,
  joinImportGroupFiles,
  normalizeImportStem,
  normalizeKey,
  normalizeManifest,
  normalizeOptionValues,
  parseMultilineList,
  readCommonEnvironmentProfiles,
  sanitizeCommonEnvironmentDrafts
} from '../lib/stackCatalog'

const loading = ref(false)
const checking = ref(false)
const configSaving = ref(false)
const commonSaving = ref(false)
const configVisible = ref(false)
const manifestVisible = ref(false)
const manifestLoading = ref(false)
const manifestSaving = ref(false)
const manifestValidating = ref(false)
const deletingApp = ref(false)
const pageTab = ref('monitoring')
const manifestUsesGenerated = ref(true)
const manifestEditor = ref('')
const form = ref(null)
const catalog = ref({})
const stackStatus = ref(null)
const preflightResult = ref(null)
const preflightSections = ref([])
const namespaceOptions = ref([])
const storageClasses = ref([])
const activeMonitoringApp = ref(null)
const activeManifestApp = ref(null)
const {
  commonConfig,
  lastSelectedCommonEnvironment,
  commonEnvironmentOptions,
  syncSelectedCommonEnvironmentDraft,
  loadSelectedCommonEnvironmentDraft,
  handleCommonEnvironmentChange,
  addCommonEnvironment,
  removeCommonEnvironment,
  resolveConfiguredCommonEnvironment,
  buildCommonConfigPayload,
  applyCommonConfigToPayload,
  applyCommonEnvironmentToPayload
} = useCommonEnvironment()

const {
  resolveApplicationSpec,
  resolveSharedApplicationValues,
  mergeApplicationSpec,
  compactApplicationSpec,
  mergeApplicationParameters,
  shouldDropLegacyBuiltinParameter,
  shouldUseCatalogManifest,
  countEnabledApplications
} = useApplicationSpec({ form, catalog, resolveConfiguredCommonEnvironment })

const {
  applicationEditorVisible,
  appSaving,
  appValidating,
  parameterizing,
  applicationEditor,
  applicationEditorTitle,
  applicationEditorVisibleParameters,
  nginxConfigParameter,
  openStandardEditor,
  openCustomEditor,
  addParameterRow,
  removeParameterRow,
  parameterizeEditorYAML,
  validateApplicationEditor,
  saveApplicationEditor,
  deleteCurrentEditorApplication
} = useApplicationEditor({ form, resolveApplicationSpec, loadData, deleteCustomApplication })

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
const {
  installDialogVisible,
  installSubmitting,
  bulkInstalling,
  operatingKey,
  operatingGroupKey,
  installTarget,
  installEnvironmentSummary,
  installDialogTitle,
  installDialogConfirmText,
  installDialogHelpText,
  openInstallAllMonitoringDialog,
  installMonitoringGroup,
  installMonitoringItem,
  openInstallDialog,
  openUninstallDialog,
  confirmEnvironmentAction,
  enabledDeploymentCount
} = useInstallActions({
  form,
  monitoringItems,
  commonConfig,
  syncSelectedCommonEnvironmentDraft,
  applyCommonConfigToPayload,
  applyCommonEnvironmentToPayload,
  resolveApplicationSpec,
  compactApplicationSpec,
  countEnabledApplications,
  loadData
})

const {
  yamlUploadInput,
  directoryUploadInput,
  importingDirectory,
  triggerYAMLUpload,
  triggerDirectoryUpload,
  handleYAMLFileChange,
  handleDirectoryFileChange
} = useYAMLImport({ applicationEditor, form, catalog, resolveApplicationSpec, mergeApplicationSpec, loadData })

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

const activeManifestTitle = computed(() => {
  if (!activeManifestApp.value) {
    return ''
  }
  return activeManifestApp.value.label || activeManifestApp.value.name || activeManifestApp.value.key || ''
})

const clusterCheckState = computed(() => {
  if (!preflightResult.value) {
    return { text: '尚未检查', type: 'info' }
  }
  const denied = (preflightResult.value.permissions || []).filter((item) => !item.allowed).length
  const failedApplications = (preflightResult.value.application_preflights || []).filter((item) => !item.success).length
  const failedMonitoring = (preflightResult.value.monitoring_preflights || []).filter((item) => !item.success).length
  if (!preflightResult.value.connected) {
    return { text: '连接失败', type: 'danger' }
  }
  if (denied > 0 || failedApplications > 0 || failedMonitoring > 0 || (preflightResult.value.warnings || []).length > 0) {
    return { text: '需要处理', type: 'warning' }
  }
  return { text: '检查通过', type: 'success' }
})

const applicationPreflightChecks = computed(() => preflightResult.value?.application_preflights || [])
const failedApplicationPreflightCount = computed(() => applicationPreflightChecks.value.filter((item) => !item.success).length)
const monitoringPreflightChecks = computed(() => preflightResult.value?.monitoring_preflights || [])
const failedMonitoringPreflightCount = computed(() => monitoringPreflightChecks.value.filter((item) => !item.success).length)
const deniedPermissionCount = computed(() => (preflightResult.value?.permissions || []).filter((item) => !item.allowed).length)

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
    preflightResult.value = await apiPost('/api/web/monitoring/preflight', {
      namespace: form.value.stack.namespace,
      config: form.value
    })
    preflightSections.value = ['cluster', 'monitoring', 'applications']
    storageClasses.value = preflightResult.value.storage_classes || []
    namespaceOptions.value = Array.from(new Set([...namespaceOptions.value, ...(preflightResult.value.namespaces || [])])).sort((left, right) => left.localeCompare(right, 'zh-CN'))
    const denied = (preflightResult.value.permissions || []).filter((item) => !item.allowed)
    const failedMonitoring = (preflightResult.value.monitoring_preflights || []).filter((item) => !item.success)
    const failedApplications = (preflightResult.value.application_preflights || []).filter((item) => !item.success)
    if (denied.length || failedMonitoring.length || failedApplications.length) {
      ElMessage.warning(`检查完成：缺少 ${denied.length} 项权限，${failedMonitoring.length} 个监控组件失败，${failedApplications.length} 个中间件失败`)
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


onMounted(loadData)
</script>
