---
sidebar_position: 1
---

# Requirements

 * Coroot relies heavily on eBPF, therefore, the minimum supported Linux kernel version is 4.16.
   RHEL 7 and CentOS 7 (kernel 3.10 with the eBPF backport) are supported starting from 7.6 with [limitations](/installation/rhel#rhel-7--centos-7).
 * eBPF-based continuous profiling utilizes CO-RE. CO-RE is supported by most modern Linux distributions, including:
   * Ubuntu 20.10 and above 
   * Debian 11 and above 
   * RHEL 8.2 and above 
 * Coroot gathers metrics, logs, traces, and profiles, with each telemetry signal associated with containers. In this context, a container refers to a group of processes running within a dedicated cgroup. The following container types are supported:
   * Kubernetes Pods using Docker, Containerd, or CRI-O as their runtime environment 
   * Standalone containers: Docker, Containerd, CRI-O 
   * Docker Swarm 
   * Amazon ECS tasks (EC2 launch type)
   * Systemd units: any systemd service is also considered as a container
 * Supported container orchestrators include:
   * Kubernetes: Self-managed, EKS (including basic support for AWS Fargate), GKE, AKS, OKE
   * OpenShift
   * K3s
   * MicroK8s
   * Docker Swarm
   * Amazon ECS on EC2 (see [Amazon ECS](/installation/ecs))
 * For CPU, memory, and disk recommendations, see [Sizing](/installation/sizing).
 * Limitations:
   * Coroot doesn't support Docker-in-Docker environments such as MiniKube due to eBPF limitations
   * WSL1 (Windows Subsystem for Linux) is not supported
