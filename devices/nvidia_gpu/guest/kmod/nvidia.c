// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: GPL-2.0-only
/*
 * Stub driver for the vmctl simulated GB200 GPU. It binds to the simulated
 * PCI function under the driver name "nvidia", which is how GPU inventory
 * tools find NVIDIA GPUs, verifies the simulator's register block and exposes
 * the GPU's identity in sysfs: its index and module ID within its tray, its
 * UUID, and the tray's chassis serial, slot, tray index and host ID. It does
 * not drive real hardware.
 */
#include <linux/io.h>
#include <linux/module.h>
#include <linux/pci.h>

#define NVSIM_REG_MAGIC 0x00
#define NVSIM_REG_ABI 0x04
#define NVSIM_REG_GPU_INDEX 0x08
#define NVSIM_REG_MODULE_ID 0x0c
#define NVSIM_REG_SLOT_NUMBER 0x10
#define NVSIM_REG_TRAY_INDEX 0x14
#define NVSIM_REG_HOST_ID 0x18
#define NVSIM_REG_UUID 0x20
#define NVSIM_REG_CHASSIS_SERIAL 0x50
#define NVSIM_REG_SIZE 0x60

#define NVSIM_UUID_LEN (NVSIM_REG_CHASSIS_SERIAL - NVSIM_REG_UUID)
#define NVSIM_CHASSIS_SERIAL_LEN (NVSIM_REG_SIZE - NVSIM_REG_CHASSIS_SERIAL)

#define NVSIM_MAGIC 0x3147564e /* "NVG1" */
#define NVSIM_ABI 2

struct nvsim_gpu {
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

static struct attribute *nvsim_attrs[] = {
	&dev_attr_gpu_index.attr,
	&dev_attr_module_id.attr,
	&dev_attr_slot_number.attr,
	&dev_attr_tray_index.attr,
	&dev_attr_host_id.attr,
	&dev_attr_uuid.attr,
	&dev_attr_chassis_serial.attr,
	NULL,
};
ATTRIBUTE_GROUPS(nvsim);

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
	gpu->index = ioread32(regs + NVSIM_REG_GPU_INDEX);
	gpu->module_id = ioread32(regs + NVSIM_REG_MODULE_ID);
	gpu->slot_number = ioread32(regs + NVSIM_REG_SLOT_NUMBER);
	gpu->tray_index = ioread32(regs + NVSIM_REG_TRAY_INDEX);
	gpu->host_id = ioread32(regs + NVSIM_REG_HOST_ID);
	nvsim_read_string(regs, NVSIM_REG_UUID, gpu->uuid, sizeof(gpu->uuid));
	nvsim_read_string(regs, NVSIM_REG_CHASSIS_SERIAL, gpu->chassis_serial,
			  sizeof(gpu->chassis_serial));
	pci_iounmap(pdev, regs);
	pci_set_drvdata(pdev, gpu);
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
MODULE_LICENSE("GPL");
