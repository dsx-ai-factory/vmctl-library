/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
 * SPDX-License-Identifier: MIT
 */
#include <dlfcn.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
typedef uint32_t (*dma_fn)(uintptr_t,uint64_t,void*,uint32_t,uint32_t);
typedef void (*notify_fn)(uintptr_t);
typedef uint64_t (*open_fn)(char*,dma_fn,notify_fn,uintptr_t,char*,uint32_t);
typedef uint32_t (*checkpoint_fn)(uint64_t,uint32_t,char*,uint32_t*,char*,uint32_t);
typedef void (*close_fn)(uint64_t);
static unsigned dma_calls;
static uint32_t dma(uintptr_t ctx,uint64_t addr,void* buf,uint32_t len,uint32_t write){(void)ctx;(void)addr;(void)buf;(void)len;(void)write;dma_calls++;return 8;}
static void notify(uintptr_t ctx){(void)ctx;}
int main(int argc,char**argv){
 if(argc!=4)return 2;
 void*lib=dlopen(argv[1],RTLD_NOW|RTLD_LOCAL);if(!lib){fprintf(stderr,"%s\n",dlerror());return 1;}
 open_fn open=(open_fn)dlsym(lib,"VMDeviceOpenFrozen");checkpoint_fn checkpoint=(checkpoint_fn)dlsym(lib,"VMDeviceCheckpoint");close_fn close=(close_fn)dlsym(lib,"VMDeviceClose");
 if(!open||!checkpoint||!close){fprintf(stderr,"missing native checkpoint ABI\n");return 1;}
 char error[4096]={0};uint64_t handle=open(argv[2],dma,notify,0,error,sizeof error);
 if(!handle){fprintf(stderr,"open: %s\n",error);return 1;}
 FILE*f=fopen(argv[3],"rb");if(!f){perror("open checkpoint");return 1;}if(fseek(f,0,SEEK_END)){perror("seek");return 1;}
 long size=ftell(f);if(size<1||size>(64<<20)){fprintf(stderr,"invalid checkpoint size\n");return 1;}rewind(f);char*data=malloc((size_t)size);if(!data||fread(data,1,(size_t)size,f)!=(size_t)size){fprintf(stderr,"read checkpoint failed\n");return 1;}if(fclose(f)){perror("close checkpoint");return 1;}
 uint32_t length=(uint32_t)size;
 if(checkpoint(handle,3,data,&length,error,sizeof error)){fprintf(stderr,"deserialize: %s\n",error);return 1;}free(data);
 if(checkpoint(handle,4,NULL,NULL,error,sizeof error)){fprintf(stderr,"resume: %s\n",error);return 1;}
 if(dma_calls){fprintf(stderr,"unexpected guest DMA during restore/reattach: %u\n",dma_calls);return 1;}
 close(handle);printf("PASS: captured live-DPA native state deserialized and resumed without guest DMA\n");return 0;
}
