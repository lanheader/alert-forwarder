package impl

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"gopkg.in/yaml.v3"
)

type rbacRoleReference struct {
	Kind      string
	Namespace string
	Name      string
}

func collectDeclaredRBACRoles(documents []resourceDocument) map[rbacRoleReference]struct{} {
	roles := make(map[rbacRoleReference]struct{})
	for _, document := range documents {
		switch document.Kind {
		case "Role":
			roles[rbacRoleReference{Kind: document.Kind, Namespace: document.Namespace, Name: document.Name}] = struct{}{}
		case "ClusterRole":
			roles[rbacRoleReference{Kind: document.Kind, Name: document.Name}] = struct{}{}
		}
	}
	return roles
}

func (c *KubernetesClient) preflightDeclaredRoleBinding(
	ctx context.Context,
	document resourceDocument,
	declaredRoles map[rbacRoleReference]struct{},
) (bool, string, error) {
	if document.Kind != "RoleBinding" && document.Kind != "ClusterRoleBinding" {
		return false, "", nil
	}

	reference, err := bindingRoleReference(document)
	if err != nil {
		return false, "", err
	}
	if _, ok := declaredRoles[reference]; !ok {
		return false, "", nil
	}

	roleMapping, ok := lookupResourceMapping("rbac.authorization.k8s.io/v1", reference.Kind)
	if !ok {
		return false, "", fmt.Errorf("Binding 引用了不支持的角色类型 %q", reference.Kind)
	}
	rolePath := resourcePath(roleMapping, reference.Namespace, reference.Name)
	request, err := c.newRequest(ctx, http.MethodGet, rolePath, nil)
	if err != nil {
		return false, "", err
	}
	if err := c.do(request, nil); err == nil {
		return false, "", nil
	} else if !errors.Is(err, errKubernetesNotFound) {
		return false, "", fmt.Errorf("检查同批次 %s %q 失败: %w", reference.Kind, reference.Name, err)
	}

	verb, err := c.bindingWriteVerb(ctx, document)
	if err != nil {
		return false, "", err
	}
	bindingMapping, _ := lookupResourceMapping(document.APIVersion, document.Kind)
	resourceName := ""
	if verb != "create" {
		resourceName = document.Name
	}
	allowed, err := c.canI(ctx, "rbac.authorization.k8s.io", bindingMapping.Resource, verb, document.Namespace, resourceName)
	if err != nil {
		return false, "", fmt.Errorf("检查 %s %s 权限失败: %w", verb, bindingMapping.Resource, err)
	}
	if !allowed {
		return false, "", fmt.Errorf("缺少 %s %s %q 的权限", verb, bindingMapping.Resource, document.Name)
	}

	message := fmt.Sprintf("同批次 %s %q 将在实际安装时先创建，已完成 %s 权限预检", reference.Kind, reference.Name, verb)
	return true, message, nil
}

func bindingRoleReference(document resourceDocument) (rbacRoleReference, error) {
	var binding struct {
		RoleRef struct {
			Kind string `yaml:"kind"`
			Name string `yaml:"name"`
		} `yaml:"roleRef"`
	}
	if err := yaml.Unmarshal(document.Body, &binding); err != nil {
		return rbacRoleReference{}, fmt.Errorf("解析 %s roleRef 失败: %w", document.Kind, err)
	}
	kind := strings.TrimSpace(binding.RoleRef.Kind)
	name := strings.TrimSpace(binding.RoleRef.Name)
	if kind == "" || name == "" {
		return rbacRoleReference{}, fmt.Errorf("%s %q 缺少 roleRef.kind 或 roleRef.name", document.Kind, document.Name)
	}
	reference := rbacRoleReference{Kind: kind, Name: name}
	if kind == "Role" {
		reference.Namespace = document.Namespace
	}
	return reference, nil
}

func (c *KubernetesClient) bindingWriteVerb(ctx context.Context, document resourceDocument) (string, error) {
	mapping, _ := lookupResourceMapping(document.APIVersion, document.Kind)
	path := resourcePath(mapping, document.Namespace, document.Name)
	request, err := c.newRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return "", err
	}
	if err := c.do(request, nil); err == nil {
		return "patch", nil
	} else if errors.Is(err, errKubernetesNotFound) {
		return "create", nil
	} else {
		return "", fmt.Errorf("检查 %s %q 是否存在失败: %w", document.Kind, document.Name, err)
	}
}
