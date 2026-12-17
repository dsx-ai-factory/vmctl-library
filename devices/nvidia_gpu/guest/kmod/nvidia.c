// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
/*
 * Stub driver for the vmctl simulated GB200 GPU. It binds to the simulated
 * PCI function under the driver name "nvidia", which is how GPU inventory
 * tools find NVIDIA GPUs, verifies the simulator's register block and exposes
 * the GPU's identity in sysfs: its index and module ID within its tray, its
 * UUID, and the tray's chassis serial, slot, tray index and host ID. It also
 * exposes the GPU's fabric state, which the simulated NVLink switch sets over
 * the GPU's link, and the GPU's health, which the simulator's operator sets by
 * injecting or clearing a fault, and emits a change uevent whenever either
 * changes. It does not drive real hardware.
 */
#include <linux/bits.h>
#include <linux/io.h>
#include <linux/kobject.h>
#include <linux/module.h>
#include <linux/pci.h>
#include <linux/workqueue.h>

#define NVSIM_REG_MAGIC 0x00
#define NVSIM_REG_ABI 0x04
#define NVSIM_REG_GPU_INDEX 0x08
#define NVSIM_REG_MODULE_ID 0x0c
#define NVSIM_REG_SLOT_NUMBER 0x10
#define NVSIM_REG_TRAY_INDEX 0x14
#define NVSIM_REG_HOST_ID 0x18
#define NVSIM_REG_FEATURES 0x1c
#define NVSIM_REG_UUID 0x20
#define NVSIM_REG_CHASSIS_SERIAL 0x50
#define NVSIM_REG_FABRIC_STATE 0x60
#define NVSIM_REG_CLIQUE_ID 0x64
#define NVSIM_REG_FABRIC_GENERATION 0x68
#define NVSIM_REG_CLUSTER_UUID 0x70
#define NVSIM_REG_HEALTH 0x80
#define NVSIM_REG_HEALTH_GENERATION 0x84
#define NVSIM_REG_SIZE 0x88

#define NVSIM_UUID_LEN (NVSIM_REG_CHASSIS_SERIAL - NVSIM_REG_UUID)
#define NVSIM_CHASSIS_SERIAL_LEN (NVSIM_REG_FABRIC_STATE - NVSIM_REG_CHASSIS_SERIAL)

#define NVSIM_MAGIC 0x3147564e /* "NVG1" */
#define NVSIM_ABI 3

/*
 * Blocks added after the fabric block each have a bit in the features word,
 * which reads zero on a device without them.
 */
#define NVSIM_FEATURE_HEALTH BIT(0)

#define NVSIM_HEALTH_OK 0

/* How often the generations are polled; the device raises no interrupts. */
#define NVSIM_FABRIC_POLL (HZ / 2)

struct nvsim_fabric {
	u32 state;
	u32 clique_id;
	u8 cluster_uuid[16];
};

struct nvsim_gpu {
	struct pci_dev *pdev;
	void __iomem *regs;
	struct delayed_work fabric_poll;
	u32 fabric_generation;
	u32 health_generation;
	u32 features;
	u32 index;
	u32 module_id;
	u32 slot_number;
	u32 tray_index;
	u32 host_id;
	char uuid[NVSIM_UUID_LEN];
	char chassis_serial[NVSIM_CHASSIS_SERIAL_LEN];
};

#define NVSIM_U32_ATTR(field)                                                              \
	static ssize_t field##_show(struct device *dev, struct device_attribute *attr, char *buf) \
	{                                                                                  \
		struct nvsim_gpu *gpu = dev_get_drvdata(dev);                              \
		return sysfs_emit(buf, "%u\n", gpu->field);                                \
	}                                                                                  \
	static DEVICE_ATTR_RO(field)

#define NVSIM_STRING_ATTR(field)                                                           \
	static ssize_t field##_show(struct device *dev, struct device_attribute *attr, char *buf) \
	{                                                                                  \
		struct nvsim_gpu *gpu = dev_get_drvdata(dev);                              \
		return sysfs_emit(buf, "%s\n", gpu->field);                                \
	}                                                                                  \
	static DEVICE_ATTR_RO(field)

static ssize_t gpu_index_show(struct device *dev, struct device_attribute *attr, char *buf)
{
	struct nvsim_gpu *gpu = dev_get_drvdata(dev);

	return sysfs_emit(buf, "%u\n", gpu->index);
}
static DEVICE_ATTR_RO(gpu_index);
NVSIM_U32_ATTR(module_id);
NVSIM_U32_ATTR(slot_number);
NVSIM_U32_ATTR(tray_index);
NVSIM_U32_ATTR(host_id);
NVSIM_STRING_ATTR(uuid);
NVSIM_STRING_ATTR(chassis_serial);

/*
 * Reads the fabric block consistently: the generation before and after the
 * fields must match, or the switch changed it mid-read.
 */
static u32 nvsim_read_fabric(struct nvsim_gpu *gpu, struct nvsim_fabric *fabric)
{
	u32 before, after;
	int i;

	do {
		before = ioread32(gpu->regs + NVSIM_REG_FABRIC_GENERATION);
		fabric->state = ioread32(gpu->regs + NVSIM_REG_FABRIC_STATE);
		fabric->clique_id = ioread32(gpu->regs + NVSIM_REG_CLIQUE_ID);
		for (i = 0; i < 16; i++)
			fabric->cluster_uuid[i] = ioread8(gpu->regs + NVSIM_REG_CLUSTER_UUID + i);
		after = ioread32(gpu->regs + NVSIM_REG_FABRIC_GENERATION);
	} while (before != after);
	return after;
}

static ssize_t fabric_state_show(struct device *dev, struct device_attribute *attr, char *buf)
{
	struct nvsim_fabric fabric;

	nvsim_read_fabric(dev_get_drvdata(dev), &fabric);
	return sysfs_emit(buf, "%u\n", fabric.state);
}
static DEVICE_ATTR_RO(fabric_state);

static ssize_t fabric_clique_id_show(struct device *dev, struct device_attribute *attr, char *buf)
{
	struct nvsim_fabric fabric;

	nvsim_read_fabric(dev_get_drvdata(dev), &fabric);
	return sysfs_emit(buf, "%u\n", fabric.clique_id);
}
static DEVICE_ATTR_RO(fabric_clique_id);

static ssize_t fabric_cluster_uuid_show(struct device *dev, struct device_attribute *attr,
					char *buf)
{
	struct nvsim_fabric fabric;

	nvsim_read_fabric(dev_get_drvdata(dev), &fabric);
	return sysfs_emit(buf, "%pUb\n", fabric.cluster_uuid);
}
static DEVICE_ATTR_RO(fabric_cluster_uuid);

static ssize_t fabric_generation_show(struct device *dev, struct device_attribute *attr,
				      char *buf)
{
	struct nvsim_fabric fabric;

	return sysfs_emit(buf, "%u\n", nvsim_read_fabric(dev_get_drvdata(dev), &fabric));
}
static DEVICE_ATTR_RO(fabric_generation);

/* The health is one register, so a single read is consistent. */
static ssize_t health_show(struct device *dev, struct device_attribute *attr, char *buf)
{
	struct nvsim_gpu *gpu = dev_get_drvdata(dev);
	u32 health = ioread32(gpu->regs + NVSIM_REG_HEALTH);

	return sysfs_emit(buf, "%s\n", health == NVSIM_HEALTH_OK ? "ok" : "failed");
}
static DEVICE_ATTR_RO(health);

/*
 * Emits a change uevent for every fabric or health change, so udev can
 * follow it. The health generation is read only from a device that has the
 * health block.
 */
static void nvsim_fabric_poll(struct work_struct *work)
{
	struct nvsim_gpu *gpu = container_of(to_delayed_work(work), struct nvsim_gpu, fabric_poll);
	u32 fabric = ioread32(gpu->regs + NVSIM_REG_FABRIC_GENERATION);
	u32 health = gpu->health_generation;

	if (gpu->features & NVSIM_FEATURE_HEALTH)
		health = ioread32(gpu->regs + NVSIM_REG_HEALTH_GENERATION);
	if (fabric != gpu->fabric_generation || health != gpu->health_generation) {
		gpu->fabric_generation = fabric;
		gpu->health_generation = health;
		kobject_uevent(&gpu->pdev->dev.kobj, KOBJ_CHANGE);
	}
	schedule_delayed_work(&gpu->fabric_poll, NVSIM_FABRIC_POLL);
}

static struct attribute *nvsim_attrs[] = {
	&dev_attr_gpu_index.attr,
	&dev_attr_module_id.attr,
	&dev_attr_slot_number.attr,
	&dev_attr_tray_index.attr,
	&dev_attr_host_id.attr,
	&dev_attr_uuid.attr,
	&dev_attr_chassis_serial.attr,
	&dev_attr_fabric_state.attr,
	&dev_attr_fabric_clique_id.attr,
	&dev_attr_fabric_cluster_uuid.attr,
	&dev_attr_fabric_generation.attr,
	&dev_attr_health.attr,
	NULL,
};

/* A device without the health block has no health attribute. */
static umode_t nvsim_attr_visible(struct kobject *kobj, struct attribute *attr, int n)
{
	struct nvsim_gpu *gpu = dev_get_drvdata(kobj_to_dev(kobj));

	if (attr == &dev_attr_health.attr && !(gpu->features & NVSIM_FEATURE_HEALTH))
		return 0;
	return attr->mode;
}

static const struct attribute_group nvsim_group = {
	.attrs = nvsim_attrs,
	.is_visible = nvsim_attr_visible,
};

static const struct attribute_group *nvsim_groups[] = {
	&nvsim_group,
	NULL,
};

/* Reads a NUL-padded string field; the last byte always stays NUL. */
static void nvsim_read_string(void __iomem *regs, unsigned int offset, char *dst, size_t len)
{
	size_t i;

	for (i = 0; i + 1 < len; i++)
		dst[i] = ioread8(regs + offset + i);
	dst[len - 1] = '\0';
}

static int nvsim_probe(struct pci_dev *pdev, const struct pci_device_id *id)
{
	struct nvsim_gpu *gpu;
	void __iomem *regs;
	u32 magic, abi;
	int err;

	gpu = devm_kzalloc(&pdev->dev, sizeof(*gpu), GFP_KERNEL);
	if (!gpu)
		return -ENOMEM;
	gpu->pdev = pdev;
	err = pci_enable_device_mem(pdev);
	if (err)
		return err;
	err = pci_request_region(pdev, 0, "nvidia");
	if (err)
		goto disable;
	regs = pci_iomap(pdev, 0, NVSIM_REG_SIZE);
	if (!regs) {
		err = -ENOMEM;
		goto release;
	}
	magic = ioread32(regs + NVSIM_REG_MAGIC);
	abi = ioread32(regs + NVSIM_REG_ABI);
	if (magic != NVSIM_MAGIC || abi != NVSIM_ABI) {
		pci_iounmap(pdev, regs);
		dev_err(&pdev->dev,
			"not a vmctl simulated GPU: magic %#x (expected %#x), abi %u (expected %u)\n",
			magic, NVSIM_MAGIC, abi, NVSIM_ABI);
		err = -ENODEV;
		goto release;
	}
	gpu->features = ioread32(regs + NVSIM_REG_FEATURES);
	gpu->index = ioread32(regs + NVSIM_REG_GPU_INDEX);
	gpu->module_id = ioread32(regs + NVSIM_REG_MODULE_ID);
	gpu->slot_number = ioread32(regs + NVSIM_REG_SLOT_NUMBER);
	gpu->tray_index = ioread32(regs + NVSIM_REG_TRAY_INDEX);
	gpu->host_id = ioread32(regs + NVSIM_REG_HOST_ID);
	nvsim_read_string(regs, NVSIM_REG_UUID, gpu->uuid, sizeof(gpu->uuid));
	nvsim_read_string(regs, NVSIM_REG_CHASSIS_SERIAL, gpu->chassis_serial,
			  sizeof(gpu->chassis_serial));
	gpu->regs = regs;
	gpu->fabric_generation = ioread32(regs + NVSIM_REG_FABRIC_GENERATION);
	if (gpu->features & NVSIM_FEATURE_HEALTH)
		gpu->health_generation = ioread32(regs + NVSIM_REG_HEALTH_GENERATION);
	pci_set_drvdata(pdev, gpu);
	INIT_DELAYED_WORK(&gpu->fabric_poll, nvsim_fabric_poll);
	schedule_delayed_work(&gpu->fabric_poll, NVSIM_FABRIC_POLL);
	dev_info(&pdev->dev, "simulated GB200 GPU %u, module %u, %s\n", gpu->index,
		 gpu->module_id, gpu->uuid);
	return 0;

release:
	pci_release_region(pdev, 0);
disable:
	pci_disable_device(pdev);
	return err;
}

static void nvsim_remove(struct pci_dev *pdev)
{
	struct nvsim_gpu *gpu = pci_get_drvdata(pdev);

	cancel_delayed_work_sync(&gpu->fabric_poll);
	pci_iounmap(pdev, gpu->regs);
	pci_release_region(pdev, 0);
	pci_disable_device(pdev);
}

static const struct pci_device_id nvsim_ids[] = {
	{ PCI_DEVICE(PCI_VENDOR_ID_NVIDIA, 0x2941) },
	{ }
};
MODULE_DEVICE_TABLE(pci, nvsim_ids);

static struct pci_driver nvsim_driver = {
	.name = "nvidia",
	.id_table = nvsim_ids,
	.probe = nvsim_probe,
	.remove = nvsim_remove,
	.dev_groups = nvsim_groups,
};
module_pci_driver(nvsim_driver);

MODULE_DESCRIPTION("vmctl simulated GB200 GPU stub driver");
MODULE_LICENSE("Dual MIT/GPL");
