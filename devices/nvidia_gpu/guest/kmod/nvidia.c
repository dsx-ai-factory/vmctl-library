// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: GPL-2.0-only
/*
 * Stub driver for the vmctl simulated GB200 GPU. It binds to the simulated
 * PCI function under the driver name "nvidia", which is how GPU inventory
 * tools find NVIDIA GPUs, verifies the simulator's register block and exposes
 * the GPU's index within its tray. It does not drive real hardware.
 */
#include <linux/io.h>
#include <linux/module.h>
#include <linux/pci.h>

#define NVSIM_REG_MAGIC 0x00
#define NVSIM_REG_ABI 0x04
#define NVSIM_REG_GPU_INDEX 0x08
#define NVSIM_REG_SIZE 0x0c

#define NVSIM_MAGIC 0x3147564e /* "NVG1" */
#define NVSIM_ABI 1

struct nvsim_gpu {
	u32 index;
};

static ssize_t gpu_index_show(struct device *dev, struct device_attribute *attr, char *buf)
{
	struct nvsim_gpu *gpu = dev_get_drvdata(dev);

	return sysfs_emit(buf, "%u\n", gpu->index);
}
static DEVICE_ATTR_RO(gpu_index);

static struct attribute *nvsim_attrs[] = {
	&dev_attr_gpu_index.attr,
	NULL,
};
ATTRIBUTE_GROUPS(nvsim);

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
	gpu->index = ioread32(regs + NVSIM_REG_GPU_INDEX);
	pci_iounmap(pdev, regs);
	if (magic != NVSIM_MAGIC || abi != NVSIM_ABI) {
		dev_err(&pdev->dev,
			"not a vmctl simulated GPU: magic %#x (expected %#x), abi %u (expected %u)\n",
			magic, NVSIM_MAGIC, abi, NVSIM_ABI);
		err = -ENODEV;
		goto release;
	}
	pci_set_drvdata(pdev, gpu);
	dev_info(&pdev->dev, "simulated GB200 GPU %u\n", gpu->index);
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
