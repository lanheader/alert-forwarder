import { createRouter, createWebHistory } from 'vue-router'
import ReportPage from './apps/inspection/views/ReportPage.vue'
import HistoryPage from './apps/console/views/HistoryPage.vue'
import HistoryDetailPage from './apps/console/views/HistoryDetailPage.vue'
import SettingsPage from './apps/console/views/SettingsPage.vue'
import RuntimeListPage from './apps/console/views/RuntimeListPage.vue'
import DefaultRuntimePage from './apps/console/views/DefaultRuntimePage.vue'
import RuntimeProfilePage from './apps/console/views/RuntimeProfilePage.vue'
import MonitoringStackPage from './apps/monitoring/views/MonitoringStackPage.vue'
import ScrapeJobsPage from './apps/monitoring/views/ScrapeJobsPage.vue'
import AlertRulesPage from './apps/monitoring/views/AlertRulesPage.vue'
import AlertmanagerConfigPage from './apps/monitoring/views/AlertmanagerConfigPage.vue'
import ReceiverListPage from './apps/console/views/ReceiverListPage.vue'
import ReceiverDetailPage from './apps/console/views/ReceiverDetailPage.vue'
import LoginPage from './apps/console/views/LoginPage.vue'

const routes = [
  {
    path: '/login',
    component: LoginPage,
    meta: {
      public: true,
      title: '登录'
    }
  },
  {
    path: '/',
    redirect: '/report'
  },
  {
    path: '/report',
    component: ReportPage,
    meta: {
      key: 'report',
      title: '巡检报告',
      description: '查看当前命名空间的巡检结果，并支持导出巡检报告。'
    }
  },
	{
		path: '/app-store',
		component: MonitoringStackPage,
		meta: {
		  key: 'app-store',
		  title: '应用商店',
		  description: '管理监控套件、标准中间件和自定义应用目录。'
		}
	},
  {
	path: '/monitoring',
	redirect: '/app-store'
  },
  {
	path: '/monitoring/jobs',
	component: ScrapeJobsPage,
	meta: {
	  key: 'monitoring-jobs',
	  title: '采集任务',
	  description: '维护 vmagent 采集任务和目标发现规则。'
	}
  },
  {
	path: '/monitoring/rules',
	component: AlertRulesPage,
	meta: {
	  key: 'monitoring-rules',
	  title: '告警规则',
	  description: '通过表单模板或 YAML 维护 VictoriaMetrics 告警规则。'
	}
  },
  {
	path: '/monitoring/alertmanager',
	component: AlertmanagerConfigPage,
	meta: {
	  key: 'monitoring-alertmanager',
	  title: '聚合路由',
	  description: '维护 Alertmanager 分组、路由、接收器和抑制规则。'
	}
  },
  {
	path: '/monitoring/releases',
	redirect: '/app-store'
  },
  {
    path: '/history',
    component: HistoryPage,
    meta: {
      key: 'history',
      title: '告警历史',
      description: '查看真实告警转发记录、投递结果和历史详情。'
    }
  },
  {
    path: '/history/:id',
    component: HistoryDetailPage,
    meta: {
      key: 'history',
      title: '历史详情',
      description: '查看单条告警的原始内容、投递明细和处理结果。'
    }
  },
  {
    path: '/receivers',
    component: ReceiverListPage,
    meta: {
      key: 'receivers',
      title: '接收器管理',
      description: '集中维护飞书和邮件通知渠道，以及默认兜底接收器。'
    }
  },
  {
    path: '/receivers/new',
    component: ReceiverDetailPage,
    meta: {
      key: 'receivers',
      title: '新增接收器',
      description: '新增飞书机器人或邮件接收器。'
    }
  },
  {
    path: '/receivers/:id',
    component: ReceiverDetailPage,
    meta: {
      key: 'receivers',
      title: '接收器详情',
      description: '维护通知渠道、启用状态和默认兜底设置。'
    }
  },
  {
    path: '/settings',
    component: SettingsPage,
    meta: {
      key: 'settings',
      title: '基础设置',
	  description: '维护默认命名空间、VictoriaMetrics、Loki、Kubernetes 和告警过滤规则。'
    }
  },
  {
    path: '/template',
    component: RuntimeListPage,
    meta: {
      key: 'template',
		  title: '告警配置',
	      description: '按命名空间维护多套告警模板、通知接收器与启用开关。'
    }
  },
  {
    path: '/template/default',
    component: DefaultRuntimePage,
    meta: {
      key: 'template',
      title: '默认告警配置',
      description: '配置默认模板、颜色、保留策略和测试消息默认值。'
    }
  },
  {
    path: '/template/profile/new',
    component: RuntimeProfilePage,
    meta: {
      key: 'template',
      title: '新建告警配置',
      description: '为特定命名空间新增独立告警模板和接收器覆盖规则。'
    }
  },
  {
    path: '/template/profile/:id',
    component: RuntimeProfilePage,
    meta: {
      key: 'template',
      title: '告警配置详情',
      description: '维护单个命名空间的模板、颜色和通知接收器。'
    }
  },
  {
    path: '/test',
    redirect: '/template'
  }
]

const router = createRouter({
  history: createWebHistory('/ui/'),
  routes
})

export default router
